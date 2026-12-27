package session

import (
	"encoding/json"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"slices"
)

type Projection struct {
	Warning    string
	Model, CWD string
	Effort     string // "" in logs from before spec 045
	// SessionModel and SessionEffort are the --model and --effort the session started with; roles without a model use them.
	SessionModel, SessionEffort string
	// Role, Access, WorkRoot and Skills come from session_started or subagent_started (spec 036).
	Role, Access, WorkRoot string
	Skills                 []string
	Limits                 json.RawMessage
	// Context is the context_loaded data of the session.
	Context json.RawMessage
	// Subagents counts the subagents the whole session created; set by Resume.
	Subagents    int
	Instructions string
	Tools        []conn.Tool
	Items        []conn.Item
	ItemSeq      []int
}

// Project rebuilds the main agent's conversation.
func Project(events []Event) Projection { return ProjectAgent(events, "main") }

// ProjectAgent rebuilds one agent's conversation from its own events only.
func ProjectAgent(all []Event, agent string) Projection {
	var events []Event
	for _, event := range all {
		if event.Agent == agent || event.Agent == "" && agent == "main" {
			events = append(events, event)
		}
	}
	var result Projection
	add := func(item conn.Item, seq int) {
		result.Items = append(result.Items, item)
		result.ItemSeq = append(result.ItemSeq, seq)
	}
	replaced := map[int]bool{}
	markers := map[int]string{}
	// A summary takes the place of the oldest event it replaces, so the order matches the live history.
	type summary struct {
		text string
		seq  int
	}
	summaries := map[int]summary{}
	lastCompaction := 0 // reasoning from before it was dropped by the live loop (spec 040)
	for _, event := range events {
		if event.Type != "compaction" {
			continue
		}
		lastCompaction = event.Seq
		var data struct {
			Phase       string            `json:"phase"`
			ReplacedSeq []int             `json:"replaced_seq"`
			Markers     map[string]string `json:"markers"`
			Summary     string            `json:"summary"`
		}
		_ = json.Unmarshal(event.Data, &data)
		if data.Phase == "summary" && len(data.ReplacedSeq) > 0 {
			summaries[slices.Min(data.ReplacedSeq)] = summary{text: data.Summary, seq: event.Seq}
		}
		for _, seq := range data.ReplacedSeq {
			if data.Phase == "summary" {
				replaced[seq] = true
			}
			if data.Phase == "prune_tool_output" {
				markers[seq] = data.Markers[fmt.Sprint(seq)]
			}
		}
	}
	for _, event := range events {
		if s, ok := summaries[event.Seq]; ok && !replaced[s.seq] {
			add(conn.Item{Type: conn.AssistantText, Text: s.text}, s.seq)
		}
		if replaced[event.Seq] {
			continue
		}
		switch event.Type {
		case "session_started", "subagent_started":
			var data struct {
				Model         string          `json:"model"`
				Effort        string          `json:"effort"`
				SessionModel  string          `json:"session_model"`
				SessionEffort string          `json:"session_effort"`
				CWD           string          `json:"cwd"`
				Role          string          `json:"role"`
				Access        string          `json:"access"`
				WorkRoot      string          `json:"work_root"`
				Skills        []string        `json:"skills"`
				Limits        json.RawMessage `json:"limits"`
				Instructions  string          `json:"instructions"`
				Tools         []conn.Tool     `json:"tools"`
			}
			_ = json.Unmarshal(event.Data, &data)
			result.Model, result.Effort, result.CWD = data.Model, data.Effort, data.CWD
			result.SessionModel, result.SessionEffort = data.SessionModel, data.SessionEffort
			result.Role, result.Access, result.WorkRoot, result.Skills, result.Limits = data.Role, data.Access, data.WorkRoot, data.Skills, data.Limits
			result.Instructions = data.Instructions
			result.Tools = data.Tools
		case "model_changed": // /model: a resumed session keeps the model chosen last
			var data struct {
				Model  string `json:"model"`
				Effort string `json:"effort"`
			}
			if json.Unmarshal(event.Data, &data) == nil && data.Model != "" {
				result.Model, result.Effort = data.Model, data.Effort
			}
		case "context_loaded":
			result.Context = event.Data
		case "user_message":
			var data struct {
				Text  string    `json:"text"`
				Skill *SkillUse `json:"skill"`
			}
			_ = json.Unmarshal(event.Data, &data)
			add(conn.Item{Type: conn.UserText, Text: UserText(data.Skill, data.Text)}, event.Seq)
		case "model_response":
			var data struct {
				Status conn.Status `json:"status"`
				Items  []struct {
					Type      string          `json:"type"`
					Text      string          `json:"text"`
					CallID    string          `json:"call_id"`
					Name      string          `json:"name"`
					Arguments json.RawMessage `json:"arguments"`
					Raw       json.RawMessage `json:"raw"`
				} `json:"items"`
			}
			_ = json.Unmarshal(event.Data, &data)
			for _, item := range data.Items {
				if item.Type == "reasoning" && event.Seq > lastCompaction {
					add(conn.Item{Type: conn.Reasoning, Raw: item.Raw}, event.Seq)
				}
				if item.Type == "message" {
					add(conn.Item{Type: conn.AssistantText, Text: item.Text}, event.Seq)
				}
				if item.Type == "tool_call" && data.Status == conn.Completed {
					add(conn.Item{Type: conn.ToolCall, CallID: item.CallID, Name: item.Name, Arguments: item.Arguments}, event.Seq)
				}
			}
		case "tool_call_finished":
			var data struct {
				CallID string `json:"call_id"`
				Status string `json:"status"`
				Output string `json:"output"`
			}
			_ = json.Unmarshal(event.Data, &data)
			if marker, ok := markers[event.Seq]; ok {
				data.Output = marker
			}
			add(conn.Item{Type: conn.ToolResult, CallID: data.CallID, Output: data.Output, IsError: data.Status != "succeeded"}, event.Seq)
		case "tool_call_interrupted":
			var data struct {
				CallID string `json:"call_id"`
			}
			_ = json.Unmarshal(event.Data, &data)
			add(conn.Item{Type: conn.ToolResult, CallID: data.CallID, Output: "interrupted", IsError: true}, event.Seq)
		case "tool_calls_rejected":
			var data struct {
				CallIDs []string `json:"call_ids"`
			}
			_ = json.Unmarshal(event.Data, &data)
			for _, id := range data.CallIDs {
				add(conn.Item{Type: conn.ToolResult, CallID: id, Output: "rejected", IsError: true}, event.Seq)
			}
		case "compaction":
			var data struct {
				Phase       string `json:"phase"`
				Summary     string `json:"summary"`
				ReplacedSeq []int  `json:"replaced_seq"`
			}
			_ = json.Unmarshal(event.Data, &data)
			if data.Phase == "summary" && len(data.ReplacedSeq) == 0 {
				add(conn.Item{Type: conn.AssistantText, Text: data.Summary}, event.Seq)
			}
		}
	}
	return result
}
