package anthropic

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

const models = `{"data":[{"id":"claude-x","type":"model","display_name":"X","created_at":"2026-01-01T00:00:00Z","max_input_tokens":1000000,"max_tokens":128000,"capabilities":{"thinking":{"supported":true,"types":{"adaptive":{"supported":true}}},"effort":{"supported":true}}}],"has_more":false,"first_id":"claude-x","last_id":"claude-x"}`

func events(stop string, blocks ...string) string {
	var b strings.Builder
	write := func(kind, data string) { fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", kind, data) }
	write("message_start", `{"type":"message_start","message":{"id":"m","type":"message","role":"assistant","model":"claude-x","content":[],"stop_reason":null,"usage":{"input_tokens":10,"output_tokens":1,"cache_read_input_tokens":100,"cache_creation_input_tokens":20}}}`)
	for i, block := range blocks {
		parts := strings.SplitN(block, "|", 2)
		write("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":%s}`, i, parts[0]))
		if len(parts) == 2 {
			write("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":%s}`, i, parts[1]))
		}
		write("content_block_stop", fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, i))
	}
	write("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q,"stop_details":{"type":"refusal","category":"cyber"}},"usage":{"output_tokens":7}}`, stop))
	write("message_stop", `{"type":"message_stop"}`)
	return b.String()
}

type fakeAPI struct {
	mu      sync.Mutex
	bodies  []map[string]any
	raw     []string
	replies []string
	status  int
}

func (f *fakeAPI) client(t *testing.T) *Client {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k-1" {
			names := []string{}
			for name := range r.Header {
				names = append(names, name)
			}
			t.Errorf("no test key; header names %v", names)
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/v1/models") {
			fmt.Fprint(w, models)
			return
		}
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(data, &body)
		f.mu.Lock()
		f.bodies, f.raw = append(f.bodies, body), append(f.raw, string(data))
		reply := f.replies[0]
		f.replies = f.replies[1:]
		f.mu.Unlock()
		if f.status != 0 {
			w.WriteHeader(f.status)
			fmt.Fprint(w, `{"type":"error","error":{"type":"x","message":"nope"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, reply)
	}))
	t.Cleanup(s.Close)
	return New("k-1", option.WithBaseURL(s.URL), option.WithMaxRetries(0))
}

func run(t *testing.T, c *Client, r conn.Request) ([]conn.Event, error) {
	var got []conn.Event
	err := c.Stream(t.Context(), r, func(e conn.Event) error { got = append(got, e); return nil })
	return got, err
}

func TestStreamRoundTripKeepsHistoryAppendOnly(t *testing.T) {
	api := &fakeAPI{replies: []string{
		events("tool_use",
			`{"type":"thinking","thinking":"","signature":""}|{"type":"signature_delta","signature":"sig-1"}`,
			`{"type":"text","text":""}|{"type":"text_delta","text":"checking"}`,
			`{"type":"tool_use","id":"t1","name":"read_file","input":{}}|{"type":"input_json_delta","partial_json":"{\"path\":\"a\"}"}`,
			`{"type":"tool_use","id":"t2","name":"read_file","input":{}}|{"type":"input_json_delta","partial_json":"{\"path\":\"b\"}"}`),
		events("end_turn", `{"type":"text","text":""}|{"type":"text_delta","text":"done"}`),
	}}
	c := api.client(t)
	listed, err := c.Models(t.Context())
	if err != nil || len(listed) != 1 || listed[0].ContextWindow != 1000000 || len(listed[0].Efforts) != 3 {
		var ce *conn.Error
		_ = errors.As(err, &ce)
		t.Fatalf("%#v %v %v", listed, err, ce.Cause)
	}
	tools := []conn.Tool{{Name: "read_file", Description: "read", Schema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`)}}
	items := []conn.Item{{Type: conn.UserText, Text: "go"}}
	first, err := run(t, c, conn.Request{Model: "claude-x", Effort: "low", Instructions: "sys", Tools: tools, Items: items})
	if err != nil {
		t.Fatal(err)
	}
	var calls []conn.Event
	var reasoning json.RawMessage
	for _, e := range first {
		switch e.Type {
		case conn.ToolCallDone:
			calls = append(calls, e)
		case conn.ReasoningDone:
			reasoning = e.Raw
		case conn.TextDelta:
			if e.Text != "checking" {
				t.Fatal(e.Text)
			}
		}
	}
	final := first[len(first)-1]
	if len(calls) != 2 || string(calls[0].Arguments) != `{"path":"a"}` || final.Usage.InputTokens != 130 || final.Usage.CacheReadTokens != 100 || final.Usage.CacheWriteTokens != 20 || final.Usage.OutputTokens != 7 {
		t.Fatalf("%#v %#v", calls, final)
	}
	body := api.bodies[0]
	if body["cache_control"] == nil || body["thinking"].(map[string]any)["type"] != "adaptive" || body["output_config"].(map[string]any)["effort"] != "low" || body["max_tokens"].(float64) != 32000 {
		t.Fatalf("%v", body)
	}
	// What the loop sends next: reasoning (the whole assistant message), the calls, then both results.
	items = append(items, conn.Item{Type: conn.Reasoning, Raw: reasoning}, conn.Item{Type: conn.AssistantText, Text: "checking"},
		conn.Item{Type: conn.ToolCall, CallID: "t1", Name: "read_file", Arguments: calls[0].Arguments},
		conn.Item{Type: conn.ToolCall, CallID: "t2", Name: "read_file", Arguments: calls[1].Arguments},
		conn.Item{Type: conn.ToolResult, CallID: "t1", Output: "A"},
		conn.Item{Type: conn.ToolResult, CallID: "t2", Output: "missing", IsError: true})
	if _, err := run(t, c, conn.Request{Model: "claude-x", Instructions: "sys", Tools: tools, Items: items}); err != nil {
		t.Fatal(err)
	}
	sent := api.bodies[1]["messages"].([]any)
	if len(sent) != 3 {
		t.Fatalf("%d messages: %v", len(sent), sent)
	}
	assistant, _ := json.Marshal(sent[1])
	if !strings.Contains(string(assistant), `"signature":"sig-1"`) || !strings.Contains(string(assistant), `"id":"t2"`) {
		t.Fatalf("%s", assistant)
	}
	results := sent[2].(map[string]any)["content"].([]any)
	if len(results) != 2 || results[1].(map[string]any)["is_error"] != true {
		t.Fatalf("%v", results)
	}
	// Append-only: the first request's messages are a prefix of the second's.
	firstMessages, _ := json.Marshal(api.bodies[0]["messages"])
	secondMessages, _ := json.Marshal(sent[:1])
	if string(firstMessages) != string(secondMessages) {
		t.Fatalf("%s\n%s", firstMessages, secondMessages)
	}
}

func TestStreamStopsAndErrors(t *testing.T) {
	api := &fakeAPI{replies: []string{events("refusal", `{"type":"text","text":""}|{"type":"text_delta","text":"x"}`)}}
	if _, err := run(t, api.client(t), conn.Request{Model: "claude-x"}); !conn.IsCategory(err, conn.Refused) {
		t.Fatal(err)
	}
	api = &fakeAPI{replies: []string{events("max_tokens", `{"type":"tool_use","id":"t1","name":"f","input":{}}|{"type":"input_json_delta","partial_json":"{\"a\":"}`)}}
	if _, err := run(t, api.client(t), conn.Request{Model: "claude-x"}); !conn.IsCategory(err, conn.Network) {
		t.Fatal("cut:", err)
	}
	for status, category := range map[int]conn.Category{401: conn.LoginRequired, 429: conn.UsageLimit, 529: conn.Unavailable, 400: conn.BadRequest} {
		api = &fakeAPI{status: status, replies: []string{""}}
		_, err := run(t, api.client(t), conn.Request{Model: "claude-x"})
		if !conn.IsCategory(err, category) || strings.Contains(fmt.Sprint(err), "k-1") {
			t.Errorf("%d: %v", status, err)
		}
	}
}

func TestReasoningOfChatGPTIsNotSentToClaude(t *testing.T) {
	sent, err := json.Marshal(messages([]conn.Item{
		{Type: conn.UserText, Text: "hi"},
		{Type: conn.Reasoning, Raw: json.RawMessage(`[{"type":"reasoning","encrypted_content":"secret-1"}]`)},
		{Type: conn.AssistantText, Text: "checking"},
	}))
	if err != nil || strings.Contains(string(sent), "secret-1") || !strings.Contains(string(sent), "checking") {
		t.Fatalf("%s %v", sent, err)
	}
}
