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
	model := fake.New(nil, []fake.Step{{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "x", Name: "shell"}, {Type: conn.Final, Status: conn.Incomplete}}}})
	loop := Loop{Connection: model, Model: "test", MaxSteps: 1, Execute: func(string, []byte) (string, error) { t.Fatal("tool executed"); return "", nil }}
	result, err := loop.Run(t.Context(), "hi")
	if err != nil || result.Rejected != 1 {
		t.Fatalf("%#v %v", result, err)
	}
}
