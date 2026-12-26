package agent

import (
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

type Compaction struct {
	Phase    string
	Replaced []int
	Summary  string
	Markers  map[int]string
}

// forcedWindow makes any history pass the compaction threshold (window minus the 16384 kept for the answer).
const forcedWindow = 16385

// Compactable tells whether a compaction forced now would change items: more than ten tool outputs to prune, or
// more than six messages from the person, so the ones before the last six can be summarized.
func Compactable(items []conn.Item) bool {
	_, actions := Compact(items, 0, 2, forcedWindow)
	return len(actions) > 0
}

func Compact(items []conn.Item, inputTokens, estimate, window int) ([]conn.Item, []Compaction) {
	if window <= 0 {
		window = 128000 // Conservative default when the model listing has no window (spec 035).
	}
	if inputTokens+estimate <= window-16384 {
		return items, nil
	}
	items = append([]conn.Item(nil), items...)
	var actions []Compaction
	toolResults := make([]int, 0)
	for i, item := range items {
		if item.Type == conn.ToolResult {
			toolResults = append(toolResults, i)
		}
	}
	if len(toolResults) > 10 {
		replace := toolResults[:len(toolResults)-10]
		markers := make(map[int]string, len(replace))
		for _, index := range replace {
			old := items[index]
			marker := fmt.Sprintf("[older %s tool output omitted: %d bytes, error=%t]", old.CallID, len(old.Output), old.IsError)
			items[index] = conn.Item{Type: conn.ToolResult, CallID: old.CallID, Output: marker, IsError: old.IsError}
			markers[index] = marker
			estimate -= (len(old.Output) - len(marker)) / 4
		}
		actions = append(actions, Compaction{Phase: "prune_tool_output", Replaced: append([]int(nil), replace...), Markers: markers})
	}
	cut, users := 0, 0
	for i := len(items) - 1; i >= 0; i-- {
		if items[i].Type == conn.UserText {
			users++
			if users == 6 {
				cut = i
				break
			}
		}
	}
	if inputTokens+estimate > window-16384 && users >= 6 && cut > 0 {
		summary := conn.Item{Type: conn.AssistantText, Text: "[conversation summary]"}
		replaced := make([]int, cut)
		for i := range replaced {
			replaced[i] = i
		}
		items = append([]conn.Item{summary}, items[cut:]...)
		actions = append(actions, Compaction{Phase: "summary", Replaced: replaced, Summary: summary.Text})
	}
	return items, actions
}
