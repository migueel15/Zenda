// Package dory talks to the local Dory API: providers, projects, threads and
// their server-sent events. It never logs the token.
package dory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultURL is where Dory listens unless the user changed its config.
	DefaultURL = "http://127.0.0.1:7700"

	KeyURL      = "ZENDA_DORY_URL"
	KeyProvider = "ZENDA_QUICKPROMPT_PROVIDER"
	KeyModel    = "ZENDA_QUICKPROMPT_MODEL"
	KeyEffort   = "ZENDA_QUICKPROMPT_EFFORT"
	KeyProject  = "ZENDA_QUICKPROMPT_PROJECT"
)

// Client is one connection to a Dory node.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// New builds a client for baseURL. An empty URL falls back to DefaultURL.
func New(baseURL, token string) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = DefaultURL
	}
	return &Client{
		BaseURL: baseURL,
		Token:   strings.TrimSpace(token),
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

// ThreadURL is the web page of a thread.
func (c *Client) ThreadURL(id string) string {
	return c.BaseURL + "/threads/" + url.PathEscape(id)
}

// Health is the public answer of a Dory node.
type Health struct {
	App     string `json:"app"`
	NodeID  string `json:"node_id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

func (c *Client) Health(ctx context.Context) (Health, error) {
	var out Health
	err := c.do(ctx, http.MethodGet, "/api/health", nil, &out)
	if err == nil && out.App != "dory" {
		return out, errors.New("another program answers on the Dory port")
	}
	return out, err
}

// NodeInfo describes the node that answers.
type NodeInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// NodeResponse is GET /api/node: the node and the providers it detected.
type NodeResponse struct {
	Node      NodeInfo   `json:"node"`
	Providers []Provider `json:"providers"`
}

func (c *Client) Node(ctx context.Context) (NodeResponse, error) {
	var out NodeResponse
	err := c.do(ctx, http.MethodGet, "/api/node", nil, &out)
	return out, err
}

// Provider is one harness detected on a node.
type Provider struct {
	ID         string  `json:"id"`
	Driver     string  `json:"driver"`
	DriverName string  `json:"driver_name"`
	Name       string  `json:"name"`
	Installed  bool    `json:"installed"`
	Enabled    bool    `json:"enabled"`
	LoggedIn   bool    `json:"logged_in"`
	Models     []Model `json:"models"`
}

// Model is one model a provider offers, with its reasoning efforts.
type Model struct {
	Slug    string   `json:"slug"`
	Name    string   `json:"name"`
	Efforts []string `json:"efforts"`
}

func (c *Client) Providers(ctx context.Context) ([]Provider, error) {
	var out []Provider
	err := c.do(ctx, http.MethodGet, "/api/nodes/local/providers", nil, &out)
	return out, err
}

// Available keeps the providers that are enabled and have a session.
func Available(providers []Provider) []Provider {
	out := make([]Provider, 0, len(providers))
	for _, provider := range providers {
		if provider.Enabled && provider.LoggedIn {
			out = append(out, provider)
		}
	}
	return out
}

// Project is one project of Dory.
type Project struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func (c *Client) Projects(ctx context.Context) ([]Project, error) {
	var out []Project
	err := c.do(ctx, http.MethodGet, "/api/projects", nil, &out)
	if out == nil {
		out = []Project{}
	}
	return out, err
}

// CreateThreadRequest starts a thread on the local node. Without ProjectID
// Dory keeps it in the node's scratch folder.
type CreateThreadRequest struct {
	ProjectID *string `json:"project_id"`
	Provider  string  `json:"provider"`
	Model     string  `json:"model"`
	Effort    string  `json:"effort,omitempty"`
	Text      string  `json:"text"`
}

type createThreadResponse struct {
	ThreadID string `json:"thread_id"`
}

// CreateThread sends the first message and returns the new thread id.
func (c *Client) CreateThread(ctx context.Context, request CreateThreadRequest) (string, error) {
	var out createThreadResponse
	err := c.do(ctx, http.MethodPost, "/api/threads", request, &out)
	if err != nil {
		return "", err
	}
	if out.ThreadID == "" {
		return "", errors.New("Dory no devolvió el id del hilo")
	}
	return out.ThreadID, nil
}

// ThreadView is the part of GET /api/threads/{id} this client uses.
type ThreadView struct {
	ID  string `json:"id"`
	Seq int    `json:"seq"`
}

func (c *Client) Thread(ctx context.Context, id string) (ThreadView, error) {
	var out ThreadView
	err := c.do(ctx, http.MethodGet, "/api/threads/"+url.PathEscape(id), nil, &out)
	return out, err
}

// SendMessage adds a user message to an existing thread.
func (c *Client) SendMessage(ctx context.Context, id, text string) error {
	body := map[string]any{"text": text, "files": []string{}}
	return c.do(ctx, http.MethodPost, "/api/threads/"+url.PathEscape(id)+"/messages", body, nil)
}

// Interrupt stops the turn that is running in a thread.
func (c *Client) Interrupt(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/api/threads/"+url.PathEscape(id)+"/interrupt", nil, nil)
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		request.Header.Set("Authorization", "Bearer "+c.Token)
	}
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("no se pudo conectar con Dory en %s: %w", c.BaseURL, err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return responseError(response)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(out); err != nil {
		return fmt.Errorf("respuesta inválida de Dory: %w", err)
	}
	return nil
}

type errorEnvelope struct {
	Error struct {
		Code    string         `json:"code"`
		Message string         `json:"message"`
		Params  map[string]any `json:"params"`
	} `json:"error"`
}

// responseError keeps Dory's own message and never reads the request, so the
// token cannot end up in an error.
func responseError(response *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	var envelope errorEnvelope
	if json.Unmarshal(raw, &envelope) == nil && envelope.Error.Message != "" {
		if envelope.Error.Code != "" {
			return fmt.Errorf("%s: %s", envelope.Error.Code, envelope.Error.Message)
		}
		return errors.New(envelope.Error.Message)
	}
	return fmt.Errorf("Dory respondió %s", response.Status)
}
