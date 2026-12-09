package dory

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Status is the contract of `zenda dory status`.
type Status struct {
	Configured bool   `json:"configured"`
	Reachable  bool   `json:"reachable"`
	URL        string `json:"url"`
	Node       string `json:"node"`
	Error      string `json:"error"`
}

// Status checks the health of the node and, when a token is configured, who
// answers. A failure is reported in the Error field, not as a Go error, so the
// shell can always draw the panel.
func (c *Client) Status(ctx context.Context) Status {
	status := Status{Configured: c.Token != "", URL: c.BaseURL}
	health, err := c.Health(ctx)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	status.Reachable = true
	status.Node = health.NodeID
	if !status.Configured {
		status.Error = "token de Dory no configurado"
		return status
	}
	node, err := c.Node(ctx)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	if node.Node.ID != "" {
		status.Node = node.Node.ID
	}
	return status
}

// Event is one line of the JSON contract the shell reads from `dory send`.
type Event struct {
	Type    string `json:"type"`
	ID      string `json:"id,omitempty"`
	URL     string `json:"url,omitempty"`
	Text    string `json:"text,omitempty"`
	Name    string `json:"name,omitempty"`
	Title   string `json:"title,omitempty"`
	Status  string `json:"status,omitempty"`
	Message string `json:"message,omitempty"`
}

// ThreadEvent is one line of Dory's SSE stream.
type ThreadEvent struct {
	Type    string          `json:"type"`
	ItemID  string          `json:"item_id"`
	Payload json.RawMessage `json:"payload"`
}

type deltaPayload struct {
	ID      string `json:"id"`
	Role    string `json:"role"`
	Text    string `json:"text"`
	Replace bool   `json:"replace"`
}

type streamMessage struct {
	ID   string    `json:"id"`
	Role string    `json:"role"`
	Text string    `json:"text"`
	Tool *ToolCall `json:"tool"`
}

// ToolCall is the part of a tool activity this client summarizes.
type ToolCall struct {
	Kind    string     `json:"kind"`
	Name    string     `json:"name"`
	Command string     `json:"command"`
	Path    string     `json:"path"`
	Lines   string     `json:"lines"`
	URL     string     `json:"url"`
	Query   string     `json:"query"`
	Agent   string     `json:"agent"`
	Summary string     `json:"summary"`
	Server  string     `json:"server"`
	Tool    string     `json:"tool"`
	Files   []FileEdit `json:"files"`
}

// FileEdit is one file of an edit tool call.
type FileEdit struct {
	Path string `json:"path"`
}

// sseEvent is one decoded server-sent event.
type sseEvent struct {
	ID   string
	Name string
	Data []byte
}

// scanSSE calls emit for every event of an SSE body. Comments and events
// without data are ignored, as the stream uses them for pings.
func scanSSE(reader io.Reader, emit func(sseEvent) error) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	var id, name string
	var data []string
	dispatch := func() error {
		if len(data) == 0 {
			id, name, data = "", "", nil
			return nil
		}
		event := sseEvent{ID: id, Name: name, Data: []byte(strings.Join(data, "\n"))}
		id, name, data = "", "", nil
		return emit(event)
	}
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			if err := dispatch(); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, found := strings.Cut(line, ":")
		if !found {
			field, value = line, ""
		}
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			name = value
		case "data":
			data = append(data, value)
		case "id":
			id = value
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return dispatch()
}

// Stream reads a thread's events after seq and emits deltas and tool activity.
// It returns the status of the turn when Dory reports turn.ended.
func (c *Client) Stream(ctx context.Context, threadID string, after int, emit func(Event) error) (string, error) {
	path := "/api/threads/" + url.PathEscape(threadID) + "/stream?after=" + strconv.Itoa(after)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("Accept", "text/event-stream")
	if c.Token != "" {
		request.Header.Set("Authorization", "Bearer "+c.Token)
	}
	client := &http.Client{}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("no se pudo abrir el stream de Dory: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", responseError(response)
	}

	translation := streamTranslation{}
	var status string
	err = scanSSE(response.Body, func(event sseEvent) error {
		if event.Name != "delta" && event.Name != "thread" {
			return nil
		}
		var item ThreadEvent
		if event.Name == "delta" {
			item = ThreadEvent{Type: "delta", Payload: event.Data}
		} else if err := json.Unmarshal(event.Data, &item); err != nil {
			return nil
		}
		events, ended, err := translation.apply(item)
		if err != nil {
			return err
		}
		for _, output := range events {
			if err := emit(output); err != nil {
				return err
			}
		}
		if ended != "" {
			status = ended
			return errStreamEnded
		}
		return nil
	})
	if errors.Is(err, errStreamEnded) {
		err = nil
	}
	if err != nil {
		return "", err
	}
	if status == "" {
		return "", errors.New("el stream de Dory terminó antes de acabar el turno")
	}
	return status, nil
}

var errStreamEnded = errors.New("stream ended")

// streamTranslation turns Dory's events into the shell contract, removing
// duplicates from replayed whole texts and from tool start/end pairs.
type streamTranslation struct {
	texts map[string]string
	tools map[string]bool
}

func (t *streamTranslation) apply(item ThreadEvent) ([]Event, string, error) {
	if t.texts == nil {
		t.texts = map[string]string{}
		t.tools = map[string]bool{}
	}
	switch item.Type {
	case "delta":
		var payload deltaPayload
		if err := json.Unmarshal(item.Payload, &payload); err != nil {
			return nil, "", nil
		}
		if payload.Role != "assistant" {
			return nil, "", nil
		}
		text := t.reconcile(payload.ID, payload.Text, payload.Replace)
		if text == "" {
			return nil, "", nil
		}
		return []Event{{Type: "delta", Text: text}}, "", nil
	case "item.started", "item.completed":
		var message streamMessage
		if err := json.Unmarshal(item.Payload, &message); err != nil {
			return nil, "", nil
		}
		var events []Event
		if message.Tool != nil {
			if !t.tools[message.ID] {
				t.tools[message.ID] = true
				events = append(events, Event{Type: "tool", Name: toolName(message.Tool), Title: toolTitle(message.Tool)})
			}
		} else if item.Type == "item.completed" && message.Role == "assistant" {
			if text := t.reconcile(message.ID, message.Text, true); text != "" {
				events = append(events, Event{Type: "delta", Text: text})
			}
		}
		return events, "", nil
	case "turn.ended":
		var payload struct {
			Reason string `json:"reason"`
		}
		if err := json.Unmarshal(item.Payload, &payload); err != nil {
			return nil, "failed", nil
		}
		switch payload.Reason {
		case "completed", "failed", "interrupted":
			return nil, payload.Reason, nil
		default:
			return nil, "failed", nil
		}
	}
	return nil, "", nil
}

// reconcile returns the part of text the caller has not seen yet. A replayed
// whole text replaces the local copy, so only its new suffix is emitted.
func (t *streamTranslation) reconcile(id, text string, replace bool) string {
	if text == "" {
		return ""
	}
	seen := t.texts[id]
	if !replace {
		t.texts[id] = seen + text
		return text
	}
	if strings.HasPrefix(text, seen) {
		suffix := text[len(seen):]
		t.texts[id] = text
		return suffix
	}
	t.texts[id] = text
	return text
}

func toolName(tool *ToolCall) string {
	if tool.Name != "" {
		return tool.Name
	}
	return tool.Kind
}

func toolTitle(tool *ToolCall) string {
	var title string
	switch {
	case tool.Summary != "":
		title = tool.Summary
	case tool.Command != "":
		title = tool.Command
	case tool.Query != "":
		title = tool.Query
	case tool.URL != "":
		title = tool.URL
	case tool.Path != "":
		title = tool.Path
		if tool.Lines != "" {
			title += ":" + tool.Lines
		}
	case len(tool.Files) > 0:
		paths := make([]string, 0, len(tool.Files))
		for _, file := range tool.Files {
			if file.Path != "" {
				paths = append(paths, file.Path)
			}
		}
		title = strings.Join(paths, ", ")
	case tool.Agent != "":
		title = tool.Agent
	case tool.Server != "" || tool.Tool != "":
		title = strings.TrimPrefix(tool.Server+"/"+tool.Tool, "/")
	}
	if title == "" {
		title = toolName(tool)
	}
	return truncate(title, 120)
}

func truncate(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit-1]) + "…"
}
