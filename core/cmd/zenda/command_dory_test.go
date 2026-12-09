package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/migueel15/Zenda/core/internal/dory"
)

func TestDorySendEmitsTheJSONContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/threads":
			var body struct {
				Provider string `json:"provider"`
				Model    string `json:"model"`
				Text     string `json:"text"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode: %v", err)
			}
			if body.Provider != "claude" || body.Model != "haiku" || body.Text != "hola" {
				t.Errorf("thread body = %+v", body)
			}
			fmt.Fprint(w, `{"thread_id":"th1"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/threads/th1/stream":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: delta\ndata: {\"id\":\"m1\",\"role\":\"assistant\",\"text\":\"Hola\"}\n\n")
			fmt.Fprint(w, "event: thread\ndata: {\"type\":\"turn.ended\",\"payload\":{\"reason\":\"completed\"}}\n\n")
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv("ZENDA_DORY_URL", server.URL)
	t.Setenv("ZENDA_DORY_TOKEN", "token-for-test")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	cmd := dorySendCmd()
	cmd.SetArgs([]string{"--provider", "claude", "--model", "haiku"})
	cmd.SetIn(strings.NewReader("hola\n"))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("send: %v", err)
	}

	var events []dory.Event
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var event dory.Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		events = append(events, event)
	}
	if len(events) != 3 {
		t.Fatalf("events = %+v", events)
	}
	if events[0].Type != "thread" || events[0].ID != "th1" || !strings.Contains(events[0].URL, "/threads/th1") {
		t.Fatalf("thread = %+v", events[0])
	}
	if events[1].Type != "delta" || events[1].Text != "Hola" {
		t.Fatalf("delta = %+v", events[1])
	}
	if events[2].Type != "done" || events[2].Status != "completed" {
		t.Fatalf("done = %+v", events[2])
	}
}
