package agent

import (
	"encoding/json"
	"errors"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"strings"
	"testing"
)

func TestLoopRepeatsUntilNoToolCalls(t *testing.T) {
	model := fake.New(nil, []fake.Step{{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "x", Name: "read_file", Arguments: []byte(`{"path":"a"}`)}, {Type: conn.Final, Status: conn.Completed}}}, {Events: []conn.Event{{Type: conn.TextDelta, Text: "done"}, {Type: conn.Final, Status: conn.Completed}}}})
	loop := Loop{Connection: model, Model: "test", Instructions: "fixed", MaxSteps: 3, Tools: testTools, Execute: func(name string, args []byte) (string, error) { return "ok", nil }}
	result, err := loop.Run(t.Context(), "fix")
	if err != nil || result.Text != "done" || result.Steps != 2 {
		t.Fatalf("%#v %v", result, err)
	}
	if len(model.Requests()) != 2 {
		t.Fatalf("requests=%d", len(model.Requests()))
	}
}

func TestLoopCompactionLogProjectsRealSummary(t *testing.T) {
	log, err := session.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if err := log.Append("session_started", 0, map[string]any{"instructions": "fixed", "tools": []any{}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		if i < 8 {
			if err := log.Append("user_message", i, map[string]any{"text": "question"}); err != nil {
				t.Fatal(err)
			}
		}
		id := string(rune('a' + i))
		if err := log.Append("model_response", i, map[string]any{"status": "completed", "items": []any{map[string]any{"type": "tool_call", "call_id": id, "name": "read_file", "arguments": map[string]any{}}}}); err != nil {
			t.Fatal(err)
		}
		if err := log.Append("tool_call_finished", i, map[string]any{"call_id": id, "status": "succeeded", "output": strings.Repeat("x", 1500)}); err != nil {
			t.Fatal(err)
		}
	}
	events, _, err := session.Read(log.Path)
	if err != nil {
		t.Fatal(err)
	}
	history := session.Project(events).Items
	model := fake.New(nil, []fake.Step{{Events: []conn.Event{{Type: conn.TextDelta, Text: "real summary"}, {Type: conn.Final, Status: conn.Completed}}}, {Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}}})
	loop := Loop{Connection: model, Model: "test", History: history, Log: log, ContextWindow: 17000}
	if _, err := loop.Run(t.Context(), "continue"); err != nil {
		t.Fatal(err)
	}
	events, _, err = session.Read(log.Path)
	if err != nil {
		t.Fatal(err)
	}
	var compacted int
	for _, event := range events {
		if event.Type == "compaction" {
			var data struct {
				ReplacedSeq []int `json:"replaced_seq"`
			}
			_ = json.Unmarshal(event.Data, &data)
			if len(data.ReplacedSeq) == 0 {
				t.Errorf("compaction missing seq: %s", event.Data)
			}
			compacted++
		}
	}
	projection := session.Project(events)
	if compacted != 2 || len(projection.Items) == 0 || projection.Items[0].Text != "real summary" {
		t.Fatalf("compactions=%d projection=%#v", compacted, projection)
	}
}

func TestLoopCompactsLongHistoryWithModelSummary(t *testing.T) {
	var history []conn.Item
	for i := 0; i < 8; i++ {
		history = append(history, conn.Item{Type: conn.UserText, Text: "question"}, conn.Item{Type: conn.ToolResult, CallID: string(rune('a' + i)), Output: strings.Repeat("x", 1500)})
	}
	for i := 8; i < 12; i++ {
		history = append(history, conn.Item{Type: conn.Reasoning, Raw: []byte(`{}`)}, conn.Item{Type: conn.ToolResult, CallID: string(rune('a' + i)), Output: strings.Repeat("x", 1500)})
	}
	noReasoning := func(items []conn.Item) {
		for _, item := range items {
			if item.Type == conn.Reasoning {
				t.Errorf("reasoning sent after compaction (spec 040): Anthropic rejects a changed history before it")
			}
		}
	}
	model := fake.New(nil, []fake.Step{
		{Check: func(request conn.Request) error {
			noReasoning(request.Items)
			if !strings.Contains(request.Instructions, "Summarize") || len(request.Tools) != 0 {
				t.Errorf("summary request=%#v", request)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.TextDelta, Text: "real summary"}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: func(request conn.Request) error {
			noReasoning(request.Items)
			if len(request.Items) == 0 || request.Items[0].Text != "real summary" || request.Items[len(request.Items)-1].Text != "continue" {
				t.Errorf("items=%#v", request.Items)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	loop := Loop{Connection: model, Model: "test", History: history, ContextWindow: 17000}
	if _, err := loop.Run(t.Context(), "continue"); err != nil {
		t.Fatal(err)
	}
}

func TestLoopIncompleteRejectsCalls(t *testing.T) {
	model := fake.New(nil, []fake.Step{
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "x", Name: "shell"}, {Type: conn.Final, Status: conn.Incomplete}}},
		{Check: func(request conn.Request) error {
			last := request.Items[len(request.Items)-1]
			if last.Type != conn.ToolResult || !last.IsError || last.Output != "rejected" {
				t.Errorf("items=%#v", request.Items)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	loop := Loop{Connection: model, Model: "test", MaxSteps: 2, Tools: testTools, Execute: func(string, []byte) (string, error) { t.Fatal("tool executed"); return "", nil }}
	result, err := loop.Run(t.Context(), "hi")
	if err != nil || result.Rejected != 1 || result.Steps != 2 || len(model.Requests()) != 2 {
		t.Fatalf("%#v %v", result, err)
	}
}

func TestLoopStreamsTextAndRejectsInterruptedStream(t *testing.T) {
	model := fake.New(nil, []fake.Step{{Events: []conn.Event{{Type: conn.TextDelta, Text: "Olá"}, {Type: conn.Final, Status: conn.Completed}}}})
	var streamed string
	loop := Loop{Connection: model, Model: "test", OnText: func(delta string) error { streamed += delta; return nil }}
	result, err := loop.Run(t.Context(), "Diga olá")
	if err != nil || streamed != "Olá" || result.Text != streamed {
		t.Fatalf("stream=%q result=%#v err=%v", streamed, result, err)
	}

	interrupted := fake.New(nil, []fake.Step{{Events: []conn.Event{{Type: conn.Final, Status: conn.StreamInterrupted}}}})
	if _, err := (Loop{Connection: interrupted, Model: "test"}).Run(t.Context(), "hello"); err == nil {
		t.Fatal("interrupted stream reported success")
	}
}

func TestLoopSendsAssistantTextBeforeToolResult(t *testing.T) {
	model := fake.New(nil, []fake.Step{
		{Events: []conn.Event{{Type: conn.TextDelta, Text: "checking"}, {Type: conn.ToolCallDone, CallID: "read-1", Name: "read_file", Arguments: []byte(`{"path":"a"}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: func(request conn.Request) error {
			if len(request.Items) != 4 || request.Items[1].Type != conn.AssistantText || request.Items[1].Text != "checking" {
				t.Errorf("items=%#v", request.Items)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	loop := Loop{Connection: model, Model: "test", MaxSteps: 3, Tools: testTools, Execute: func(string, []byte) (string, error) { return "contents", nil }}
	if _, err := loop.Run(t.Context(), "check"); err != nil {
		t.Fatal(err)
	}
}

func TestLoopKeepsToolOutputWhenTheToolFails(t *testing.T) {
	model := fake.New(nil, []fake.Step{
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "sh-1", Name: "shell", Arguments: []byte(`{"command":"go test"}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: func(request conn.Request) error {
			last := request.Items[len(request.Items)-1]
			if !last.IsError || last.Output != "--- FAIL: TestSum\nexit status 1" {
				t.Errorf("result=%#v", last)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	loop := Loop{Connection: model, Model: "test", MaxSteps: 3, Tools: testTools, Execute: func(string, []byte) (string, error) {
		return "--- FAIL: TestSum\n", errors.New("exit status 1")
	}}
	if _, err := loop.Run(t.Context(), "fix"); err != nil {
		t.Fatal(err)
	}
}

var testTools = []conn.Tool{{Name: "read_file"}, {Name: "shell"}}

func TestLoopKeepsReasoningFirstAndGroupsCallsBeforeResults(t *testing.T) {
	var order []string
	model := fake.New(nil, []fake.Step{
		{Events: []conn.Event{{Type: conn.ReasoningDone, Raw: []byte(`{"r":1}`)}, {Type: conn.TextDelta, Text: "t"}, {Type: conn.ToolCallDone, CallID: "a", Name: "read_file", Arguments: []byte(`{"path":"a"}`)}, {Type: conn.ToolCallDone, CallID: "b", Name: "read_file", Arguments: []byte(`{"path":"b"}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: func(r conn.Request) error {
			for _, item := range r.Items {
				order = append(order, string(item.Type)+item.CallID)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	loop := Loop{Connection: model, Model: "test", MaxSteps: 3, Tools: testTools, Execute: func(string, []byte) (string, error) { return "ok", nil }}
	if _, err := loop.Run(t.Context(), "go"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, ","); got != "user_text,reasoning,assistant_text,tool_calla,tool_callb,tool_resulta,tool_resultb" {
		t.Fatal(got)
	}
}

// TestLoopCompactNowCompactsAShortHistory: /compact summarizes a history far below the window (spec 043).
func TestLoopCompactNowCompactsAShortHistory(t *testing.T) {
	var history []conn.Item
	for range 7 {
		history = append(history, conn.Item{Type: conn.UserText, Text: "question"}, conn.Item{Type: conn.AssistantText, Text: "answer"})
	}
	if !Compactable(history) || Compactable(history[:12]) {
		t.Fatal("Compactable must need more than six messages from the person")
	}
	var sent []conn.Request
	model := fake.New(nil, []fake.Step{
		{Check: func(r conn.Request) error { sent = append(sent, r); return nil }, Events: []conn.Event{{Type: conn.TextDelta, Text: "the summary"}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: func(r conn.Request) error { sent = append(sent, r); return nil }, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	loop := Loop{Connection: model, Model: "test", History: history, ContextWindow: 1_000_000, CompactNow: true}
	if _, err := loop.Run(t.Context(), "next"); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || len(sent[1].Items) >= len(history)+1 {
		t.Fatalf("requests %d, items in the turn %d", len(sent), len(sent[1].Items))
	}
}
