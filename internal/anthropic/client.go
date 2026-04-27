package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	Endpoint = "https://api.anthropic.com/v1/messages"
	Version  = "2023-06-01"
)

type Client struct {
	apiKey string
	http   *http.Client
}

func New(apiKey string, timeout time.Duration) *Client {
	return &Client{apiKey: apiKey, http: &http.Client{Timeout: timeout}}
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type MessagesRequest struct {
	Model       string    `json:"model"`
	MaxTokens   int       `json:"max_tokens"`
	Temperature float64   `json:"temperature,omitempty"`
	Messages    []Message `json:"messages"`
	System      string    `json:"system,omitempty"`
}

type ContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type APIError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type MessagesResponse struct {
	ID         string         `json:"id"`
	Type       string         `json:"type"`
	Role       string         `json:"role"`
	Content    []ContentBlock `json:"content"`
	StopReason string         `json:"stop_reason"`
	Model      string         `json:"model"`
	Usage      Usage          `json:"usage"`
	Error      *APIError      `json:"error,omitempty"`
}

func (c *Client) Messages(ctx context.Context, req MessagesRequest) (*MessagesResponse, int, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, 0, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", c.apiKey)
	httpReq.Header.Set("anthropic-version", Version)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	var mr MessagesResponse
	if err := json.Unmarshal(raw, &mr); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("decode (%d): %s", resp.StatusCode, string(raw))
	}
	if mr.Error != nil {
		return &mr, resp.StatusCode, fmt.Errorf("anthropic: %s", mr.Error.Message)
	}
	if resp.StatusCode >= 400 {
		return &mr, resp.StatusCode, fmt.Errorf("http %d: %s", resp.StatusCode, string(raw))
	}
	return &mr, resp.StatusCode, nil
}

func (r *MessagesResponse) Text() string {
	var out string
	for _, b := range r.Content {
		if b.Type == "text" {
			out += b.Text
		}
	}
	return out
}

// IsRefusal returns true when stop_reason indicates the model refused via
// Anthropic's refusal mechanism (rare; usually refusals come as text).
func (r *MessagesResponse) IsRefusal() bool {
	return r.StopReason == "refusal"
}
