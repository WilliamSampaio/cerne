// Package chat is the connection to OpenAI-compatible Chat Completions providers, such as NVIDIA (spec 040).
package chat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

// DefaultWindow is the context window used when the provider does not list one (FR-009).
const DefaultWindow = 32768

type Client struct {
	base, key string
	http      *http.Client
}

func New(base, key string, client *http.Client) *Client {
	if client == nil {
		client = http.DefaultClient
	}
	return &Client{base: strings.TrimRight(base, "/"), key: key, http: client}
}

func (c *Client) do(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, &conn.Error{Category: conn.Network, Cause: err}
	}
	if res.StatusCode/100 != 2 {
		defer res.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, classify(res.StatusCode, data)
	}
	return res, nil
}

func classify(status int, body []byte) error {
	category := conn.BadRequest
	switch {
	case status == 401 || status == 403:
		category = conn.LoginRequired
	case status == 429:
		category = conn.UsageLimit
	case status >= 500:
		category = conn.Unavailable
	}
	var payload struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(body, &payload)
	message := payload.Error.Message + payload.Detail
	if len(message) > 300 {
		message = message[:300]
	}
	return &conn.Error{Category: category, Cause: fmt.Errorf("provider response status %d %s", status, message)}
}

func (c *Client) Models(ctx context.Context) ([]conn.Model, error) {
	res, err := c.do(ctx, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var payload struct {
		Data []struct {
			ID            string `json:"id"`
			ContextLength int    `json:"context_length"`
			MaxModelLen   int    `json:"max_model_len"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		return nil, &conn.Error{Category: conn.Network, Cause: err}
	}
	models := make([]conn.Model, 0, len(payload.Data))
	for _, m := range payload.Data {
		window := max(m.ContextLength, m.MaxModelLen)
		if window == 0 {
			window = DefaultWindow
		}
		models = append(models, conn.Model{Slug: m.ID, ContextWindow: window})
	}
	return models, nil
}

type message struct {
	Role       string     `json:"role"`
	Content    *string    `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}
type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func messages(r conn.Request) []message {
	var out []message
	text := func(s string) *string { return &s }
	if r.Instructions != "" {
		out = append(out, message{Role: "system", Content: text(r.Instructions)})
	}
	for _, item := range r.Items {
		switch item.Type {
		case conn.UserText:
			out = append(out, message{Role: "user", Content: text(item.Text)})
		case conn.AssistantText:
			out = append(out, message{Role: "assistant", Content: text(item.Text)})
		case conn.ToolCall:
			call := toolCall{ID: item.CallID, Type: "function"}
			call.Function.Name, call.Function.Arguments = item.Name, string(item.Arguments)
			// Calls of one response join the assistant message before them.
			if last := len(out) - 1; last >= 0 && out[last].Role == "assistant" {
				out[last].ToolCalls = append(out[last].ToolCalls, call)
			} else {
				out = append(out, message{Role: "assistant", ToolCalls: []toolCall{call}})
			}
		case conn.ToolResult:
			out = append(out, message{Role: "tool", ToolCallID: item.CallID, Content: text(item.Output)})
		}
	}
	return out
}

func (c *Client) Stream(ctx context.Context, r conn.Request, emit func(conn.Event) error) error {
	tools := make([]map[string]any, 0, len(r.Tools))
	for _, tool := range r.Tools {
		tools = append(tools, map[string]any{"type": "function", "function": map[string]any{"name": tool.Name, "description": tool.Description, "parameters": tool.Schema}})
	}
	body := map[string]any{"model": r.Model, "messages": messages(r), "stream": true, "stream_options": map[string]any{"include_usage": true}}
	if len(tools) > 0 {
		body["tools"], body["parallel_tool_calls"] = tools, true
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	res, err := c.do(ctx, http.MethodPost, "/chat/completions", encoded)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	type partial struct{ id, name, args string }
	calls := map[int]*partial{}
	var usage *conn.Usage
	finish := ""
	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 64*1024), 8<<20)
	done := false
	for scanner.Scan() {
		data, ok := strings.CutPrefix(scanner.Text(), "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			done = true
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				Details          struct {
					CachedTokens int `json:"cached_tokens"`
				} `json:"prompt_tokens_details"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return &conn.Error{Category: conn.Network, Cause: fmt.Errorf("invalid stream chunk: %w", err)}
		}
		if chunk.Error != nil {
			return &conn.Error{Category: conn.Unavailable, Cause: errors.New(chunk.Error.Message)}
		}
		if chunk.Usage != nil {
			usage = &conn.Usage{InputTokens: chunk.Usage.PromptTokens, OutputTokens: chunk.Usage.CompletionTokens, CacheReadTokens: chunk.Usage.Details.CachedTokens}
		}
		for _, choice := range chunk.Choices {
			if choice.FinishReason != "" {
				finish = choice.FinishReason
			}
			// reasoning_content and reasoning are dropped: never shown, never logged.
			if choice.Delta.Content != "" {
				if err := emit(conn.Event{Type: conn.TextDelta, Text: choice.Delta.Content}); err != nil {
					return err
				}
			}
			for _, piece := range choice.Delta.ToolCalls {
				call := calls[piece.Index]
				if call == nil {
					call = &partial{}
					calls[piece.Index] = call
				}
				if piece.ID != "" {
					call.id = piece.ID
				}
				call.name += piece.Function.Name
				call.args += piece.Function.Arguments
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return &conn.Error{Category: conn.Network, Cause: err}
	}
	if !done {
		return &conn.Error{Category: conn.Network, Cause: errors.New("stream ended without [DONE]")}
	}
	if finish == "length" && len(calls) > 0 {
		return &conn.Error{Category: conn.Network, Cause: errors.New("response cut"), NoRetry: true}
	}
	indexes := make([]int, 0, len(calls))
	for index := range calls {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	for _, index := range indexes {
		call := calls[index]
		if call.id == "" {
			call.id = fmt.Sprintf("call_%d", index)
		}
		args := json.RawMessage(call.args)
		if call.args == "" {
			args = json.RawMessage(`{}`)
		} else if !json.Valid(args) {
			args, _ = json.Marshal(call.args) // the tool rejects it as a string: an error result, nothing runs
		}
		if err := emit(conn.Event{Type: conn.ToolCallDone, CallID: call.id, Name: call.name, Arguments: args}); err != nil {
			return err
		}
	}
	final := conn.Event{Type: conn.Final, Status: conn.Completed}
	if finish == "length" {
		final.Status = conn.Incomplete
	}
	if usage != nil {
		final.Usage = *usage
	} else {
		final.Usage.Unknown = true
	}
	return emit(final)
}
