// Package desktopmcp serves the desktop to MCP clients over stdio. It speaks
// JSON-RPC 2.0, one message per line, so it needs no external dependency.
package desktopmcp

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/migueel15/Zenda/core/internal/version"
)

// ProtocolVersion is the MCP revision this server implements.
const ProtocolVersion = "2025-06-18"

const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

// Content is one piece of a tool result. MCP defines text and image contents.
type Content struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
}

// Result is what a tool returns. IsError reports a tool failure while the
// call itself succeeds, which lets the agent read the message and retry.
type Result struct {
	Content []Content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

// Text returns a result with a single text block.
func Text(text string) Result {
	return Result{Content: []Content{{Type: "text", Text: text}}}
}

// Image returns an image block followed by an optional text block.
func Image(data []byte, mimeType, text string) Result {
	result := Result{Content: []Content{{
		Type:     "image",
		Data:     base64.StdEncoding.EncodeToString(data),
		MimeType: mimeType,
	}}}
	if text != "" {
		result.Content = append(result.Content, Content{Type: "text", Text: text})
	}
	return result
}

// Tool is one callable capability. New servers register more tools without
// changing the protocol layer.
type Tool struct {
	Name        string
	Description string
	InputSchema map[string]any
	Handler     func(ctx context.Context, arguments json.RawMessage) (Result, error)
}

// Server answers MCP requests with the tools it was built with.
type Server struct{ tools []Tool }

// NewServer returns a server that exposes tools.
func NewServer(tools ...Tool) *Server {
	return &Server{tools: tools}
}

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// notification is a request without an id. The server never answers it.
func (r request) notification() bool { return len(r.ID) == 0 }

// Serve reads requests from in until it ends and writes one JSON reply per
// line to out. It returns only when the input closes, a request cannot be
// parsed, or ctx ends.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	decoder := json.NewDecoder(bufio.NewReader(in))
	writer := bufio.NewWriter(out)
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)

	write := func(reply response) error {
		reply.JSONRPC = "2.0"
		if err := encoder.Encode(reply); err != nil {
			return err
		}
		return writer.Flush()
	}

	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			// The stream is no longer aligned, so the only useful reply is
			// the parse error and the server must stop.
			_ = write(response{ID: json.RawMessage("null"), Error: &rpcError{Code: codeParseError, Message: "invalid JSON: " + err.Error()}})
			return nil
		}

		var req request
		if err := json.Unmarshal(raw, &req); err != nil {
			if err := write(response{ID: json.RawMessage("null"), Error: &rpcError{Code: codeInvalidRequest, Message: "invalid request: " + err.Error()}}); err != nil {
				return err
			}
			continue
		}
		if req.notification() {
			continue
		}
		result, rpcErr := s.handle(ctx, req)
		reply := response{ID: req.ID}
		if rpcErr != nil {
			reply.Error = rpcErr
		} else {
			reply.Result = result
		}
		if err := write(reply); err != nil {
			return err
		}
	}
}

func (s *Server) handle(ctx context.Context, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return s.initialize(req.Params)
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return s.listTools(), nil
	case "tools/call":
		return s.callTool(ctx, req.Params)
	default:
		return nil, &rpcError{Code: codeMethodNotFound, Message: fmt.Sprintf("unknown method %q", req.Method)}
	}
}

// initialize negotiates the protocol: it echoes the requested revision when
// this server implements it and announces its own revision otherwise.
func (s *Server) initialize(params json.RawMessage) (any, *rpcError) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &rpcError{Code: codeInvalidParams, Message: "invalid initialize params: " + err.Error()}
		}
	}
	negotiated := ProtocolVersion
	if p.ProtocolVersion == ProtocolVersion {
		negotiated = p.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": negotiated,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": "zenda", "version": version.Version},
	}, nil
}

type toolInfo struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func (s *Server) listTools() any {
	tools := make([]toolInfo, 0, len(s.tools))
	for _, tool := range s.tools {
		schema := tool.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		tools = append(tools, toolInfo{Name: tool.Name, Description: tool.Description, InputSchema: schema})
	}
	return map[string]any{"tools": tools}
}

func (s *Server) callTool(ctx context.Context, params json.RawMessage) (any, *rpcError) {
	var call struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if len(params) == 0 {
		return nil, &rpcError{Code: codeInvalidParams, Message: "tools/call needs a name"}
	}
	if err := json.Unmarshal(params, &call); err != nil {
		return nil, &rpcError{Code: codeInvalidParams, Message: "invalid tools/call params: " + err.Error()}
	}
	if call.Name == "" {
		return nil, &rpcError{Code: codeInvalidParams, Message: "tools/call needs a name"}
	}
	tool := s.tool(call.Name)
	if tool == nil {
		return nil, &rpcError{Code: codeInvalidParams, Message: fmt.Sprintf("unknown tool %q", call.Name)}
	}
	if tool.Handler == nil {
		return nil, &rpcError{Code: codeInternalError, Message: fmt.Sprintf("tool %q has no handler", call.Name)}
	}
	arguments := call.Arguments
	if len(arguments) == 0 {
		arguments = json.RawMessage("{}")
	}
	result, err := tool.Handler(ctx, arguments)
	if err != nil {
		return Result{
			Content: []Content{{Type: "text", Text: err.Error()}},
			IsError: true,
		}, nil
	}
	return result, nil
}

func (s *Server) tool(name string) *Tool {
	for i := range s.tools {
		if s.tools[i].Name == name {
			return &s.tools[i]
		}
	}
	return nil
}
