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
	"strconv"
	"strings"
)

func (c *Client) Stream(ctx context.Context, r conn.Request, emit func(conn.Event) error) error {
	input := make([]any, 0, len(r.Items))
	replayed := false // the response being added went whole, with its reasoning: its text and calls are in it
	for _, item := range r.Items {
		if item.Type == conn.Reasoning {
			var output []json.RawMessage
			replayed = json.Unmarshal(item.Raw, &output) == nil // another provider's reasoning is not a list
			for _, raw := range output {
				input = append(input, raw)
			}
			continue
		}
		if replayed && (item.Type == conn.AssistantText || item.Type == conn.ToolCall) {
			continue
		}
		replayed = false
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
	if r.Effort != "" {
		body["reasoning"] = map[string]string{"effort": r.Effort}
	}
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
	scanner.Buffer(make([]byte, 4096), 8<<20)
	var eventName, data string
	completed, terminal := false, false
	emitted := map[string]bool{}
	// output is the response as it came, to send back in the next request: without its reasoning the model starts
	// each step not knowing what it had planned. It goes only with encrypted reasoning, since nothing is stored there.
	var output []json.RawMessage
	reasoned, encrypted := false, true
	call := func(id, name, raw string) error {
		if id == "" || emitted[id] {
			return nil
		}
		emitted[id] = true
		arguments := json.RawMessage(raw)
		if raw == "" {
			arguments = json.RawMessage(`{}`)
		}
		return emit(conn.Event{Type: conn.ToolCallDone, CallID: id, Name: name, Arguments: arguments})
	}
	// failure classifies the error code the service sends inside the stream, like an HTTP error.
	failure := func(code string) error {
		classified := classify(0, []byte(`{"error":{"code":`+strconv.Quote(code)+`}}`))
		if conn.IsCategory(classified, conn.Network) {
			return emit(conn.Event{Type: conn.Final, Status: conn.Failed, ErrorCode: code})
		}
		return classified
	}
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
			Item      struct {
				Type      string `json:"type"`
				CallID    string `json:"call_id"`
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
				Encrypted string `json:"encrypted_content"`
			} `json:"item"`
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
			Response struct {
				Usage struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
					InputDetails struct {
						CachedTokens int `json:"cached_tokens"`
					} `json:"input_tokens_details"`
				}
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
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
		case "response.output_item.done":
			var raw struct {
				Item json.RawMessage `json:"item"`
			}
			if err := json.Unmarshal([]byte(data), &raw); err != nil {
				return err
			}
			output = append(output, raw.Item)
			if payload.Item.Type == "reasoning" {
				reasoned, encrypted = true, encrypted && payload.Item.Encrypted != ""
			}
			if payload.Item.Type == "function_call" {
				if err := call(payload.Item.CallID, payload.Item.Name, payload.Item.Arguments); err != nil {
					return err
				}
			}
		case "response.function_call_arguments.done":
			// The documented event carries only item_id; call_id and name come with response.output_item.done.
			if err := call(payload.CallID, payload.Name, payload.Arguments); err != nil {
				return err
			}
		case "response.completed":
			completed, terminal = true, true
			if reasoned && encrypted {
				raw, err := json.Marshal(output)
				if err != nil {
					return err
				}
				if err := emit(conn.Event{Type: conn.ReasoningDone, Raw: raw}); err != nil {
					return err
				}
			}
			if err := emit(conn.Event{Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: payload.Response.Usage.InputTokens, OutputTokens: payload.Response.Usage.OutputTokens, CacheReadTokens: payload.Response.Usage.InputDetails.CachedTokens}}); err != nil {
				return err
			}
		case "response.incomplete":
			terminal = true
			if err := emit(conn.Event{Type: conn.Final, Status: conn.Incomplete}); err != nil {
				return err
			}
		case "response.failed":
			terminal = true
			if err := failure(payload.Response.Error.Code); err != nil {
				return err
			}
		case "error":
			terminal = true
			if err := failure(payload.Error.Code); err != nil {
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
		return &conn.Error{Category: conn.Network, Cause: err}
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
