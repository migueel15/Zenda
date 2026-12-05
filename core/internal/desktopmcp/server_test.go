package desktopmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// serve runs the server over a stream and returns the decoded replies.
func serve(t *testing.T, server *Server, input string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := server.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("serve: %v", err)
	}
	var replies []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var reply map[string]any
		if err := json.Unmarshal([]byte(line), &reply); err != nil {
			t.Fatalf("reply %q: %v", line, err)
		}
		replies = append(replies, reply)
	}
	return replies
}

func TestInitializeNegotiatesProtocolVersion(t *testing.T) {
	server := NewServer()
	replies := serve(t, server, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	if len(replies) != 1 {
		t.Fatalf("replies = %d", len(replies))
	}
	result, ok := replies[0]["result"].(map[string]any)
	if !ok || result["protocolVersion"] != ProtocolVersion {
		t.Fatalf("result = %#v", replies[0]["result"])
	}
	info, _ := result["serverInfo"].(map[string]any)
	if info["name"] != "zenda" {
		t.Fatalf("serverInfo = %#v", info)
	}
	if _, ok := result["capabilities"].(map[string]any)["tools"]; !ok {
		t.Fatalf("missing tools capability: %#v", result["capabilities"])
	}

	replies = serve(t, server, `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if got := replies[0]["result"].(map[string]any)["protocolVersion"]; got != ProtocolVersion {
		t.Fatalf("unsupported version answered with %v", got)
	}
}

func TestNotificationsGetNoReply(t *testing.T) {
	replies := serve(t, NewServer(), `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n")
	if len(replies) != 0 {
		t.Fatalf("notification answered: %#v", replies)
	}
}

func TestPingAndUnknownMethod(t *testing.T) {
	replies := serve(t, NewServer(), `{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"+`{"jsonrpc":"2.0","id":2,"method":"nope"}`+"\n")
	if len(replies) != 2 {
		t.Fatalf("replies = %d", len(replies))
	}
	if _, ok := replies[0]["result"].(map[string]any); !ok {
		t.Fatalf("ping result = %#v", replies[0])
	}
	rpcError, _ := replies[1]["error"].(map[string]any)
	if rpcError["code"] != float64(codeMethodNotFound) {
		t.Fatalf("error = %#v", replies[1]["error"])
	}
}

func TestToolsListAndCall(t *testing.T) {
	server := NewServer(
		Tool{
			Name:        "echo",
			Description: "echo the arguments",
			Handler: func(_ context.Context, arguments json.RawMessage) (Result, error) {
				return Text(string(arguments)), nil
			},
		},
		Tool{
			Name:        "fail",
			Description: "always fail",
			Handler: func(context.Context, json.RawMessage) (Result, error) {
				return Result{}, errors.New("boom")
			},
		},
	)
	input := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"a":1}}}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"fail"}}` + "\n"
	replies := serve(t, server, input)
	if len(replies) != 3 {
		t.Fatalf("replies = %d", len(replies))
	}

	tools := replies[0]["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 2 {
		t.Fatalf("tools = %#v", tools)
	}
	first := tools[0].(map[string]any)
	if first["name"] != "echo" || first["description"] != "echo the arguments" {
		t.Fatalf("tool = %#v", first)
	}
	if schema, _ := first["inputSchema"].(map[string]any); schema["type"] != "object" {
		t.Fatalf("schema = %#v", first["inputSchema"])
	}

	echo := replies[1]["result"].(map[string]any)
	content := echo["content"].([]any)[0].(map[string]any)
	if content["type"] != "text" || content["text"] != `{"a":1}` {
		t.Fatalf("echo = %#v", echo)
	}
	if echo["isError"] != nil {
		t.Fatalf("successful call marked as error: %#v", echo)
	}

	fail := replies[2]["result"].(map[string]any)
	if fail["isError"] != true {
		t.Fatalf("tool error not reported: %#v", fail)
	}
	if text := fail["content"].([]any)[0].(map[string]any)["text"]; text != "boom" {
		t.Fatalf("error text = %v", text)
	}
}

func TestUnknownToolIsProtocolError(t *testing.T) {
	replies := serve(t, NewServer(), `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"missing"}}`+"\n")
	rpcError, _ := replies[0]["error"].(map[string]any)
	if rpcError["code"] != float64(codeInvalidParams) {
		t.Fatalf("error = %#v", replies[0]["error"])
	}
}

func TestMalformedInputReturnsParseError(t *testing.T) {
	replies := serve(t, NewServer(), "not json\n")
	rpcError, _ := replies[0]["error"].(map[string]any)
	if rpcError["code"] != float64(codeParseError) {
		t.Fatalf("error = %#v", replies[0]["error"])
	}
	if replies[0]["id"] != nil {
		t.Fatalf("parse error id = %#v", replies[0]["id"])
	}
}
