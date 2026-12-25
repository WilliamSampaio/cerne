package agent

import (
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"testing"
)

func TestCompactPrunesOldToolOutputsAndThenSummarizes(t *testing.T) {
	items := make([]conn.Item, 0, 14)
	for i := 0; i < 14; i++ {
		items = append(items, conn.Item{Type: conn.ToolResult, CallID: string(rune(i)), Output: "long"})
	}
	got, actions := Compact(items, 100, 100, 200)
	if len(actions) != 2 || actions[0].Phase != "prune_tool_output" || actions[1].Phase != "summary" || len(got) != 7 {
		t.Fatalf("%d %#v %d", len(got), actions, len(got))
	}
}
func TestCompactDoesNothingBelowThreshold(t *testing.T) {
	items := []conn.Item{{Type: conn.UserText, Text: "hi"}}
	got, actions := Compact(items, 1, 1, 100000)
	if len(actions) != 0 || len(got) != 1 {
		t.Fatal(got, actions)
	}
}
