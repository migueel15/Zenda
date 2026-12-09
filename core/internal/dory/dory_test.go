package dory

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return New(server.URL, "secret-token")
}

func TestClientReadsNodeProvidersAndProjects(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer secret-token" {
			t.Errorf("Authorization = %q", got)
		}
		switch r.URL.Path {
		case "/api/health":
			fmt.Fprint(w, `{"app":"dory","node_id":"node-1"}`)
		case "/api/node":
			fmt.Fprint(w, `{"node":{"id":"node-1","name":"home"},"providers":[]}`)
		case "/api/nodes/local/providers":
			fmt.Fprint(w, `[
				{"id":"claude","name":"Claude Code","enabled":true,"logged_in":true,"models":[{"slug":"haiku","name":"Haiku 5.5"}]},
				{"id":"other","name":"Other","enabled":false,"logged_in":true,"models":[]}
			]`)
		case "/api/projects":
			fmt.Fprint(w, `[{"id":"p1","slug":"zenda","name":"Zenda"}]`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	ctx := context.Background()
	health, err := client.Health(ctx)
	if err != nil || health.App != "dory" || health.NodeID != "node-1" {
		t.Fatalf("Health = %+v, %v", health, err)
	}
	node, err := client.Node(ctx)
	if err != nil || node.Node.ID != "node-1" {
		t.Fatalf("Node = %+v, %v", node, err)
	}
	providers, err := client.Providers(ctx)
	if err != nil || len(providers) != 2 {
		t.Fatalf("Providers = %+v, %v", providers, err)
	}
	available := Available(providers)
	if len(available) != 1 || available[0].ID != "claude" {
		t.Fatalf("Available = %+v", available)
	}
	projects, err := client.Projects(ctx)
	if err != nil || len(projects) != 1 || projects[0].Slug != "zenda" {
		t.Fatalf("Projects = %+v, %v", projects, err)
	}
}

func TestClientCreatesSendsAndInterrupts(t *testing.T) {
	var created CreateThreadRequest
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/threads":
			if err := json.NewDecoder(r.Body).Decode(&created); err != nil {
				t.Errorf("decode: %v", err)
			}
			fmt.Fprint(w, `{"thread_id":"thread-1"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/threads/thread-1/messages":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["text"] != "hola" {
				t.Errorf("message body = %v", body)
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/threads/thread-1/interrupt":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/threads/thread-1":
			fmt.Fprint(w, `{"id":"thread-1","seq":7}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	ctx := context.Background()
	project := "p1"
	id, err := client.CreateThread(ctx, CreateThreadRequest{ProjectID: &project, Provider: "claude", Model: "haiku", Text: "hola"})
	if err != nil || id != "thread-1" {
		t.Fatalf("CreateThread = %q, %v", id, err)
	}
	if created.ProjectID == nil || *created.ProjectID != "p1" || created.Provider != "claude" {
		t.Fatalf("request = %+v", created)
	}
	if err := client.SendMessage(ctx, "thread-1", "hola"); err != nil {
		t.Fatal(err)
	}
	view, err := client.Thread(ctx, "thread-1")
	if err != nil || view.Seq != 7 {
		t.Fatalf("Thread = %+v, %v", view, err)
	}
	if err := client.Interrupt(ctx, "thread-1"); err != nil {
		t.Fatal(err)
	}
}

func TestStatusReportsConfigurationAndReachability(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/health":
			fmt.Fprint(w, `{"app":"dory","node_id":"node-1"}`)
		case "/api/node":
			fmt.Fprint(w, `{"node":{"id":"node-1"}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	status := client.Status(context.Background())
	if !status.Configured || !status.Reachable || status.Node != "node-1" || status.Error != "" {
		t.Fatalf("Status = %+v", status)
	}
	client.Token = ""
	status = client.Status(context.Background())
	if status.Configured || !status.Reachable || status.Error == "" {
		t.Fatalf("Status without token = %+v", status)
	}
}

func TestErrorDoesNotLeakTheToken(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"code":"unauthorized","message":"invalid token"}}`)
	})
	_, err := client.Providers(context.Background())
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("error = %v", err)
	}
}

func TestScanSSEJoinsMultilineData(t *testing.T) {
	var events []sseEvent
	err := scanSSE(strings.NewReader(": ping\n\nevent: delta\r\ndata: one\r\ndata: two\r\nid: 7\r\n\r\n"), func(event sseEvent) error {
		events = append(events, event)
		return nil
	})
	if err != nil || len(events) != 1 {
		t.Fatalf("scanSSE = %v, %v", events, err)
	}
	if events[0].Name != "delta" || string(events[0].Data) != "one\ntwo" || events[0].ID != "7" {
		t.Fatalf("event = %+v", events[0])
	}
}

func TestStreamTranslatesDeltasToolsAndEnd(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/threads/thread-1/stream" || r.URL.Query().Get("after") != "4" {
			t.Errorf("stream request = %s", r.URL.String())
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: snapshot\ndata: {\"seq\":4}\n\n")
		fmt.Fprint(w, "event: delta\ndata: {\"id\":\"m1\",\"role\":\"assistant\",\"text\":\"Ho\",\"replace\":false}\n\n")
		fmt.Fprint(w, "event: delta\ndata: {\"id\":\"m1\",\"role\":\"assistant\",\"text\":\"la\",\"replace\":false}\n\n")
		fmt.Fprint(w, "event: thread\ndata: {\"type\":\"item.started\",\"item_id\":\"t1\",\"payload\":{\"id\":\"t1\",\"role\":\"tool\",\"tool\":{\"kind\":\"command\",\"name\":\"Bash\",\"command\":\"go test ./...\"}}}\n\n")
		fmt.Fprint(w, "event: thread\ndata: {\"type\":\"item.completed\",\"item_id\":\"t1\",\"payload\":{\"id\":\"t1\",\"role\":\"tool\",\"tool\":{\"kind\":\"command\",\"name\":\"Bash\",\"command\":\"go test ./...\"}}}\n\n")
		fmt.Fprint(w, "event: thread\ndata: {\"type\":\"turn.ended\",\"payload\":{\"reason\":\"completed\"}}\n\n")
	})
	var events []Event
	status, err := client.Stream(context.Background(), "thread-1", 4, func(event Event) error {
		events = append(events, event)
		return nil
	})
	if err != nil || status != "completed" {
		t.Fatalf("Stream = %q, %v", status, err)
	}
	if len(events) != 3 {
		t.Fatalf("events = %+v", events)
	}
	if events[0].Type != "delta" || events[0].Text != "Ho" || events[1].Text != "la" {
		t.Fatalf("deltas = %+v", events)
	}
	if events[2].Type != "tool" || events[2].Name != "Bash" || events[2].Title != "go test ./..." {
		t.Fatalf("tool = %+v", events[2])
	}
}

func TestStreamSkipsTextAlreadyReplayed(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: delta\ndata: {\"id\":\"m1\",\"role\":\"assistant\",\"text\":\"Hola\",\"replace\":false}\n\n")
		fmt.Fprint(w, "event: delta\ndata: {\"id\":\"m1\",\"role\":\"assistant\",\"text\":\"Hola mundo\",\"replace\":true}\n\n")
		fmt.Fprint(w, "event: thread\ndata: {\"type\":\"item.completed\",\"item_id\":\"m1\",\"payload\":{\"id\":\"m1\",\"role\":\"assistant\",\"text\":\"Hola mundo!\"}}\n\n")
		fmt.Fprint(w, "event: thread\ndata: {\"type\":\"turn.ended\",\"payload\":{\"reason\":\"completed\"}}\n\n")
	})
	var texts []string
	_, err := client.Stream(context.Background(), "thread-1", 0, func(event Event) error {
		if event.Type == "delta" {
			texts = append(texts, event.Text)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(texts, ""); got != "Hola mundo!" {
		t.Fatalf("text = %q, fragments %v", got, texts)
	}
}

func TestStreamFailsWhenItEndsWithoutDone(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: delta\ndata: {\"id\":\"m1\",\"role\":\"assistant\",\"text\":\"x\"}\n\n")
	})
	if _, err := client.Stream(context.Background(), "thread-1", 0, func(Event) error { return nil }); err == nil {
		t.Fatal("Stream accepted a truncated stream")
	}
}
