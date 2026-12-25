package session

import (
	"encoding/json"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

type Projection struct {
	Warning      string
	Instructions string
	Tools        []conn.Tool
	Items        []conn.Item
}

func Project(events []Event) Projection {
	var result Projection
	replaced := map[int]bool{}
	for _, event := range events {
		if event.Type != "compaction" {
			continue
		}
		var data struct {
			ReplacedSeq []int `json:"replaced_seq"`
		}
		_ = json.Unmarshal(event.Data, &data)
		for _, seq := range data.ReplacedSeq {
			replaced[seq] = true
		}
	}
	for _, event := range events {
		if replaced[event.Seq] {
			continue
		}
		switch event.Type {
		case "session_started":
			var data struct {
				Instructions string      `json:"instructions"`
				Tools        []conn.Tool `json:"tools"`
			}
			_ = json.Unmarshal(event.Data, &data)
			result.Instructions = data.Instructions
			result.Tools = data.Tools
		case "user_message":
			var data struct {
				Text string `json:"text"`
			}
			_ = json.Unmarshal(event.Data, &data)
			result.Items = append(result.Items, conn.Item{Type: conn.UserText, Text: data.Text})
		case "model_response":
			var data struct {
				Status conn.Status `json:"status"`
				Items  []struct {
					Type      string          `json:"type"`
					Text      string          `json:"text"`
					CallID    string          `json:"call_id"`
					Name      string          `json:"name"`
					Arguments json.RawMessage `json:"arguments"`
				} `json:"items"`
			}
			_ = json.Unmarshal(event.Data, &data)
			for _, item := range data.Items {
				if item.Type == "message" {
					result.Items = append(result.Items, conn.Item{Type: conn.AssistantText, Text: item.Text})
				}
				if item.Type == "tool_call" && data.Status == conn.Completed {
					result.Items = append(result.Items, conn.Item{Type: conn.ToolCall, CallID: item.CallID, Name: item.Name, Arguments: item.Arguments})
				}
			}
		case "tool_call_finished":
			var data struct {
				CallID string `json:"call_id"`
				Status string `json:"status"`
				Output string `json:"output"`
			}
			_ = json.Unmarshal(event.Data, &data)
			result.Items = append(result.Items, conn.Item{Type: conn.ToolResult, CallID: data.CallID, Output: data.Output, IsError: data.Status != "succeeded"})
		case "tool_call_interrupted":
			var data struct {
				CallID string `json:"call_id"`
			}
			_ = json.Unmarshal(event.Data, &data)
			result.Items = append(result.Items, conn.Item{Type: conn.ToolResult, CallID: data.CallID, Output: "interrupted", IsError: true})
		case "tool_calls_rejected":
			var data struct {
				CallIDs []string `json:"call_ids"`
			}
			_ = json.Unmarshal(event.Data, &data)
			for _, id := range data.CallIDs {
				result.Items = append(result.Items, conn.Item{Type: conn.ToolResult, CallID: id, Output: "rejected", IsError: true})
			}
		case "compaction":
			var data struct {
				Phase   string `json:"phase"`
				Summary string `json:"summary"`
			}
			_ = json.Unmarshal(event.Data, &data)
			if data.Phase == "summary" {
				result.Items = append(result.Items, conn.Item{Type: conn.AssistantText, Text: data.Summary})
			}
			if data.Phase == "prune_tool_output" {
				result.Items = append(result.Items, conn.Item{Type: conn.AssistantText, Text: "[older tool output omitted]"})
			}
		}
	}
	return result
}
