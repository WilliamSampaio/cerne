package agent

import "github.com/WilliamSampaio/cerne-cli/internal/harness/conn"

type Compaction struct {
	Phase    string
	Replaced []int
	Summary  string
}

func Compact(items []conn.Item, inputTokens, estimate, window int) ([]conn.Item, []Compaction) {
	if window <= 0 || inputTokens+estimate <= window-16384 {
		return items, nil
	}
	var actions []Compaction
	toolResults := make([]int, 0)
	for i, item := range items {
		if item.Type == conn.ToolResult {
			toolResults = append(toolResults, i)
		}
	}
	if len(toolResults) > 10 {
		replace := toolResults[:len(toolResults)-10]
		for _, index := range replace {
			items[index] = conn.Item{Type: conn.ToolResult, CallID: items[index].CallID, Output: "[older tool output omitted]", IsError: items[index].IsError}
		}
		actions = append(actions, Compaction{Phase: "prune_tool_output"})
	}
	if inputTokens+estimate > window-16384 && len(items) > 6 {
		cut := len(items) - 6
		summary := conn.Item{Type: conn.AssistantText, Text: "[conversation summary]"}
		items = append([]conn.Item{summary}, items[cut:]...)
		actions = append(actions, Compaction{Phase: "summary", Summary: summary.Text})
	}
	return items, actions
}
