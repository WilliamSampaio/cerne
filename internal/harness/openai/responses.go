package openai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"io"
	"net/http"
	"strings"
)

func (c *Client) Stream(ctx context.Context, r conn.Request, emit func(conn.Event) error) error {
	input := make([]map[string]any, 0, len(r.Items))
	for _, item := range r.Items {
		switch item.Type {
		case conn.UserText:
			input = append(input, map[string]any{"type": "message", "role": "user", "content": item.Text})
		case conn.AssistantText:
			input = append(input, map[string]any{"type": "message", "role": "assistant", "content": item.Text})
		case conn.ToolCall:
			input = append(input, map[string]any{"type": "function_call", "call_id": item.CallID, "name": item.Name, "arguments": string(item.Arguments)})
		case conn.ToolResult:
			input = append(input, map[string]any{"type": "function_call_output", "call_id": item.CallID, "output": item.Output})
		}
	}
	tools := make([]map[string]any, 0, len(r.Tools))
	for _, tool := range r.Tools {
		var schema any
		_ = json.Unmarshal(tool.Schema, &schema)
		tools = append(tools, map[string]any{"type": "function", "name": tool.Name, "description": tool.Description, "parameters": schema})
	}
	body := map[string]any{"model": r.Model, "instructions": r.Instructions, "input": input, "tools": tools, "store": false, "stream": true}
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBase+"/responses", bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return &conn.Error{Category: conn.Network, Cause: err}
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		data, _ := io.ReadAll(res.Body)
		return classify(res.StatusCode, data)
	}
	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var eventName, data string
	completed, terminal := false, false
	flush := func() error {
		if data == "" {
			return nil
		}
		var payload struct {
			Type      string `json:"type"`
			Delta     string `json:"delta"`
			CallID    string `json:"call_id"`
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
			Response  struct {
				Usage struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
				}
			} `json:"response"`
		}
		if err := json.Unmarshal([]byte(data), &payload); err != nil {
			return err
		}
		kind := payload.Type
		if kind == "" {
			kind = eventName
		}
		switch kind {
		case "response.output_text.delta":
			if err := emit(conn.Event{Type: conn.TextDelta, Text: payload.Delta}); err != nil {
				return err
			}
		case "response.function_call_arguments.done":
			arguments := json.RawMessage(payload.Arguments)
			if payload.Arguments == "" {
				arguments = json.RawMessage(`{}`)
			}
			if err := emit(conn.Event{Type: conn.ToolCallDone, CallID: payload.CallID, Name: payload.Name, Arguments: arguments}); err != nil {
				return err
			}
		case "response.completed":
			completed, terminal = true, true
			if err := emit(conn.Event{Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: payload.Response.Usage.InputTokens, OutputTokens: payload.Response.Usage.OutputTokens}}); err != nil {
				return err
			}
		case "response.incomplete":
			terminal = true
			if err := emit(conn.Event{Type: conn.Final, Status: conn.Incomplete}); err != nil {
				return err
			}
		case "response.failed":
			terminal = true
			if err := emit(conn.Event{Type: conn.Final, Status: conn.Failed, ErrorCode: payload.Type}); err != nil {
				return err
			}
		case "error":
			terminal = true
			if err := emit(conn.Event{Type: conn.Final, Status: conn.Failed, ErrorCode: payload.Type}); err != nil {
				return err
			}
		}
		eventName = ""
		data = ""
		return nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		}
		if strings.HasPrefix(line, "data:") {
			data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
		if line == "" {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if err := flush(); err != nil {
		return err
	}
	if !terminal && !completed {
		return emit(conn.Event{Type: conn.Final, Status: conn.StreamInterrupted})
	}
	return nil
}

func (c *Client) String() string {
	if c == nil {
		return "<nil>"
	}
	return fmt.Sprintf("openai(%s)", c.apiBase)
}
