package agent

import (
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"strings"
	"testing"
)

func TestCompactPrunesOldToolOutputsAndThenSummarizes(t *testing.T) {
	items := make([]conn.Item, 0, 22)
	for i := 0; i < 8; i++ {
		items = append(items, conn.Item{Type: conn.UserText, Text: "question"})
		items = append(items, conn.Item{Type: conn.ToolResult, CallID: string(rune(i)), Output: strings.Repeat("x", 1500)})
	}
	for i := 8; i < 12; i++ {
		items = append(items, conn.Item{Type: conn.ToolResult, CallID: string(rune(i)), Output: strings.Repeat("x", 1500)})
	}
	got, actions := Compact(items, 0, 4500, 17000)
	if len(actions) != 2 || actions[0].Phase != "prune_tool_output" || len(actions[0].Replaced) != 2 || actions[1].Phase != "summary" || len(actions[1].Replaced) != 4 || len(got) != 17 {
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
