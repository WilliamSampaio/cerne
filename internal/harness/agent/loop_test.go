package agent

import (
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"testing"
)

func TestLoopRepeatsUntilNoToolCalls(t *testing.T) {
	model := fake.New(nil, []fake.Step{{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "x", Name: "read_file", Arguments: []byte(`{"path":"a"}`)}, {Type: conn.Final, Status: conn.Completed}}}, {Events: []conn.Event{{Type: conn.TextDelta, Text: "done"}, {Type: conn.Final, Status: conn.Completed}}}})
	loop := Loop{Connection: model, Model: "test", Instructions: "fixed", MaxSteps: 3, Execute: func(name string, args []byte) (string, error) { return "ok", nil }}
	result, err := loop.Run(t.Context(), "fix")
	if err != nil || result.Text != "done" || result.Steps != 2 {
		t.Fatalf("%#v %v", result, err)
	}
	if len(model.Requests()) != 2 {
		t.Fatalf("requests=%d", len(model.Requests()))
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
	loop := Loop{Connection: model, Model: "test", MaxSteps: 2, Execute: func(string, []byte) (string, error) { t.Fatal("tool executed"); return "", nil }}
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
	loop := Loop{Connection: model, Model: "test", MaxSteps: 3, Execute: func(string, []byte) (string, error) { return "contents", nil }}
	if _, err := loop.Run(t.Context(), "check"); err != nil {
		t.Fatal(err)
	}
}
