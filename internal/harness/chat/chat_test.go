package chat

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

func server(t *testing.T, status int, body string, seen *map[string]any) *Client {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k-123" {
			t.Errorf("auth %q", r.Header.Get("Authorization"))
		}
		if seen != nil {
			data, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(data, seen)
		}
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(s.Close)
	return New(s.URL+"/v1/", "k-123", s.Client())
}

func collect(t *testing.T, c *Client, r conn.Request) ([]conn.Event, error) {
	var events []conn.Event
	err := c.Stream(t.Context(), r, func(e conn.Event) error { events = append(events, e); return nil })
	return events, err
}

func sse(chunks ...string) string {
	var b strings.Builder
	for _, c := range chunks {
		b.WriteString("data: " + c + "\n\n")
	}
	return b.String()
}

func TestStreamTranslatesAndJoinsCalls(t *testing.T) {
	var seen map[string]any
	c := server(t, 200, sse(
		`{"choices":[{"delta":{"reasoning_content":"secret thoughts"}}]}`,
		`{"choices":[{"delta":{"content":"he"}}]}`,
		`{"choices":[{"delta":{"content":"llo"}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":1,"id":"b","function":{"name":"read_file","arguments":"{\"pa"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"list","arguments":""}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":1,"function":{"arguments":"th\":\"a\"}"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":2,"id":"c","function":{"name":"x","arguments":"{bad"}}]}}],"usage":null}`,
		`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
		`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":4}}}`,
		`[DONE]`), &seen)
	request := conn.Request{Model: "m", Instructions: "be good", Tools: []conn.Tool{{Name: "read_file", Description: "d", Schema: json.RawMessage(`{"type":"object"}`)}}, Items: []conn.Item{
		{Type: conn.UserText, Text: "q"},
		{Type: conn.Reasoning, Raw: json.RawMessage(`{"x":1}`)},
		{Type: conn.AssistantText, Text: "t"},
		{Type: conn.ToolCall, CallID: "1", Name: "read_file", Arguments: json.RawMessage(`{"path":"a"}`)},
		{Type: conn.ToolCall, CallID: "2", Name: "read_file", Arguments: json.RawMessage(`{}`)},
		{Type: conn.ToolResult, CallID: "1", Output: "ok"},
		{Type: conn.ToolResult, CallID: "2", Output: "boom", IsError: true},
	}}
	events, err := collect(t, c, request)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(seen["messages"])
	want := `[{"content":"be good","role":"system"},{"content":"q","role":"user"},{"content":"t","role":"assistant","tool_calls":[{"function":{"arguments":"{\"path\":\"a\"}","name":"read_file"},"id":"1","type":"function"},{"function":{"arguments":"{}","name":"read_file"},"id":"2","type":"function"}]},{"content":"ok","role":"tool","tool_call_id":"1"},{"content":"boom","role":"tool","tool_call_id":"2"}]`
	if string(got) != want {
		t.Fatalf("messages\n%s\n%s", got, want)
	}
	if seen["stream"] != true || seen["parallel_tool_calls"] != true || seen["stream_options"].(map[string]any)["include_usage"] != true {
		t.Fatalf("%v", seen)
	}
	var trace []string
	for _, e := range events {
		trace = append(trace, fmt.Sprintf("%s|%s|%s|%s|%s", e.Type, e.Text, e.CallID, e.Name, string(e.Arguments)))
		if strings.Contains(e.Text, "secret") {
			t.Fatal("reasoning leaked")
		}
	}
	wantTrace := `text_delta|he|||,text_delta|llo|||,tool_call_done||call_0|list|{},tool_call_done||b|read_file|{"path":"a"},tool_call_done||c|x|"{bad",final||||`
	if strings.Join(trace, ",") != wantTrace {
		t.Fatalf("%s", strings.Join(trace, ","))
	}
	if u := events[len(events)-1].Usage; u.InputTokens != 10 || u.OutputTokens != 5 || u.CacheReadTokens != 4 || u.Unknown {
		t.Fatalf("%#v", u)
	}
}

func TestStreamEndings(t *testing.T) {
	events, err := collect(t, server(t, 200, sse(`{"choices":[{"delta":{"content":"x"},"finish_reason":"stop"}]}`, `[DONE]`), nil), conn.Request{})
	if err != nil || events[len(events)-1].Status != conn.Completed || !events[len(events)-1].Usage.Unknown {
		t.Fatalf("%#v %v", events, err)
	}
	if _, err := collect(t, server(t, 200, sse(`{"choices":[{"delta":{"content":"x"}}]}`), nil), conn.Request{}); !conn.IsCategory(err, conn.Network) {
		t.Fatal("no [DONE]:", err)
	}
	cut := sse(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"f","arguments":"{"}}]},"finish_reason":"length"}]}`, `[DONE]`)
	if _, err := collect(t, server(t, 200, cut, nil), conn.Request{}); !conn.IsCategory(err, conn.Network) {
		t.Fatal("cut:", err)
	}
	for status, category := range map[int]conn.Category{401: conn.LoginRequired, 403: conn.LoginRequired, 429: conn.UsageLimit, 503: conn.Unavailable, 400: conn.BadRequest} {
		_, err := collect(t, server(t, status, `{"error":{"message":"nope"}}`, nil), conn.Request{})
		if !conn.IsCategory(err, category) || strings.Contains(fmt.Sprint(err), "k-123") {
			t.Errorf("%d: %v", status, err)
		}
	}
}

func TestModelsWindow(t *testing.T) {
	c := server(t, 200, `{"data":[{"id":"a","context_length":131072},{"id":"b","max_model_len":8192},{"id":"c"}]}`, nil)
	models, err := c.Models(t.Context())
	if err != nil || len(models) != 3 || models[0].ContextWindow != 131072 || models[1].ContextWindow != 8192 || models[2].ContextWindow != DefaultWindow {
		t.Fatalf("%#v %v", models, err)
	}
}
