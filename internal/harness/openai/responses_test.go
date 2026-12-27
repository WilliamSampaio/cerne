package openai

import (
	"bufio"
	"encoding/json"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResponsesBodyAndSSECompletion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"background", "conversation", "max_output_tokens", "metadata", "temperature", "truncation", "previous_response_id"} {
			if _, ok := body[key]; ok {
				t.Errorf("forbidden field %s", key)
			}
		}
		if body["store"] != false || body["stream"] != true {
			t.Errorf("stream flags: %#v", body)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		for _, event := range []string{`{"type":"response.output_text.delta","delta":"hello"}`, `{"type":"response.completed","response":{"usage":{"input_tokens":2,"output_tokens":1}}}`} {
			w.Write([]byte("event: " + eventType(event) + "\ndata: " + event + "\n\n"))
		}
	}))
	defer server.Close()
	client := New(ClientConfig{APIBase: server.URL, HTTP: server.Client(), Token: "token"})
	var events []conn.Event
	err := client.Stream(t.Context(), conn.Request{Model: "model", Instructions: "fixed", Items: []conn.Item{{Type: conn.UserText, Text: "hi"}}}, func(e conn.Event) error { events = append(events, e); return nil })
	if err != nil || len(events) != 2 || events[0].Text != "hello" || events[1].Status != conn.Completed {
		t.Fatalf("%#v %v", events, err)
	}
}

func TestResponsesIncompleteDoesNotProduceToolCalls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"type\":\"response.function_call_arguments.done\",\"call_id\":\"a\",\"name\":\"shell\",\"arguments\":\"{}\"}\n\ndata: {\"type\":\"response.incomplete\"}\n\n"))
	}))
	defer server.Close()
	client := New(ClientConfig{APIBase: server.URL, HTTP: server.Client(), Token: "token"})
	var events []conn.Event
	if err := client.Stream(t.Context(), conn.Request{Model: "m"}, func(e conn.Event) error { events = append(events, e); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Type != conn.ToolCallDone || events[1].Status != conn.Incomplete {
		t.Fatalf("%#v", events)
	}
}
func eventType(data string) string {
	var value struct {
		Type string `json:"type"`
	}
	_ = json.Unmarshal([]byte(data), &value)
	return value.Type
}

var _ = bufio.ErrInvalidUnreadByte
var _ = strings.NewReader

func streamEvents(t *testing.T, sse string) ([]conn.Event, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte(sse))
	}))
	defer server.Close()
	client := New(ClientConfig{APIBase: server.URL, HTTP: server.Client(), Token: "token"})
	var events []conn.Event
	err := client.Stream(t.Context(), conn.Request{Model: "m"}, func(e conn.Event) error { events = append(events, e); return nil })
	return events, err
}

func TestResponsesToolCallFromOutputItemOnce(t *testing.T) {
	// Documented shape: arguments.done has only item_id; output_item.done carries call_id and name.
	events, err := streamEvents(t, `data: {"type":"response.output_item.added","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read_file","arguments":""}}

data: {"type":"response.function_call_arguments.done","item_id":"fc_1","output_index":0,"arguments":"{\"path\":\"go.mod\"}"}

data: {"type":"response.output_item.done","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read_file","arguments":"{\"path\":\"go.mod\"}"}}

data: {"type":"response.completed","response":{"usage":{"input_tokens":1,"output_tokens":1}}}

`)
	if err != nil || len(events) != 2 || events[0].Type != conn.ToolCallDone || events[0].CallID != "call_1" || events[0].Name != "read_file" || string(events[0].Arguments) != `{"path":"go.mod"}` {
		t.Fatalf("%#v %v", events, err)
	}
}

func TestResponsesUsageHasTheCachedTokens(t *testing.T) {
	events, err := streamEvents(t, `data: {"type":"response.completed","response":{"usage":{"input_tokens":2000,"input_tokens_details":{"cached_tokens":1024},"output_tokens":5}}}

`)
	if err != nil || len(events) != 1 || events[0].Usage != (conn.Usage{InputTokens: 2000, OutputTokens: 5, CacheReadTokens: 1024}) {
		t.Fatalf("%#v %v", events, err)
	}
}

func TestResponsesStreamErrorIsClassified(t *testing.T) {
	// Real payload sent when the ChatGPT plan usage limit is reached.
	_, err := streamEvents(t, `data: {"type":"error","sequence_number":3,"error":{"message":"limit","type":"invalid_request_error","param":null,"code":"subscription_sharing_usage_limit_exceeded"}}

data: {"type":"response.failed","response":{"error":{"code":"subscription_sharing_usage_limit_exceeded"}}}

`)
	if !conn.IsCategory(err, conn.UsageLimit) {
		t.Fatalf("err = %v", err)
	}
	events, err := streamEvents(t, `data: {"type":"response.failed","response":{"error":{"code":"server_error"}}}

`)
	if err != nil || len(events) != 1 || events[0].Status != conn.Failed || events[0].ErrorCode != "server_error" {
		t.Fatalf("%#v %v", events, err)
	}
}

// Without its reasoning the model forgets its plan between two tools: the response goes back whole, in its order.
func TestReasoningGoesBackWithTheToolResults(t *testing.T) {
	const reasoning = `{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"secret-1"}`
	const callA = `{"type":"function_call","id":"fc_1","call_id":"a","name":"read_file","arguments":"{\"path\":\"a\"}"}`
	const message = `{"type":"message","role":"assistant","phase":"commentary","content":[{"type":"output_text","text":"checking"}]}`
	sse := func(items ...string) string {
		out := ""
		for _, item := range items {
			out += `data: {"type":"response.output_item.done","item":` + item + "}\n\n"
		}
		return out + `data: {"type":"response.completed","response":{}}` + "\n\n"
	}
	events, err := streamEvents(t, sse(reasoning, message, callA))
	if err != nil {
		t.Fatal(err)
	}
	var raw json.RawMessage
	for _, event := range events {
		if event.Type == conn.ReasoningDone {
			raw = event.Raw
		}
	}
	if want := "[" + reasoning + "," + message + "," + callA + "]"; string(raw) != want || events[len(events)-1].Type != conn.Final {
		t.Fatalf("raw %s\nwant %s", raw, want)
	}
	for name, items := range map[string][]string{"no reasoning": {callA}, "not encrypted": {`{"type":"reasoning","id":"rs_1"}`, callA}} {
		events, err := streamEvents(t, sse(items...))
		if err != nil || len(events) != 2 {
			t.Errorf("%s: %#v %v", name, events, err)
		}
	}

	var body struct {
		Input []map[string]any `json:"input"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(sse()))
	}))
	defer server.Close()
	client := New(ClientConfig{APIBase: server.URL, HTTP: server.Client(), Token: "token"})
	send := func(raw string) string {
		t.Helper()
		body.Input = nil
		err := client.Stream(t.Context(), conn.Request{Model: "m", Items: []conn.Item{
			{Type: conn.UserText, Text: "hi"},
			{Type: conn.Reasoning, Raw: json.RawMessage(raw)},
			{Type: conn.AssistantText, Text: "checking"},
			{Type: conn.ToolCall, CallID: "a", Name: "read_file", Arguments: json.RawMessage(`{"path":"a"}`)},
			{Type: conn.ToolResult, CallID: "a", Output: "A"},
			{Type: conn.AssistantText, Text: "done"},
		}}, func(conn.Event) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		types := ""
		for _, item := range body.Input {
			types += item["type"].(string) + " "
		}
		return types
	}
	if got := send(string(raw)); got != "message reasoning message function_call function_call_output message " || body.Input[1]["encrypted_content"] != "secret-1" || body.Input[2]["phase"] != "commentary" {
		t.Errorf("ChatGPT's reasoning: %s %v", got, body.Input)
	}
	if got := send(`{"role":"assistant","content":[]}`); got != "message message function_call function_call_output message " {
		t.Errorf("Claude's reasoning, after /model: %s", got)
	}
}

// TestEffortGoesOnlyWhenChosen (spec 045, FR-006).
func TestEffortGoesOnlyWhenChosen(t *testing.T) {
	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"type\":\"response.completed\",\"response\":{}}\n\n"))
	}))
	defer server.Close()
	client := New(ClientConfig{APIBase: server.URL, HTTP: server.Client(), Token: "token"})
	for _, effort := range []string{"", "high"} {
		if err := client.Stream(t.Context(), conn.Request{Model: "m", Effort: effort}, func(conn.Event) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if reasoning, _ := bodies[1]["reasoning"].(map[string]any); bodies[0]["reasoning"] != nil || reasoning["effort"] != "high" {
		t.Fatalf("%v", bodies)
	}
}
