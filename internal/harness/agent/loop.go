package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"strconv"
	"strings"
)

type Result struct {
	Text      string
	Steps     int
	Rejected  int
	ToolCalls int
	Failed    int
	Usage     conn.Usage
}

var (
	ErrMaxSteps          = errors.New("max steps exceeded")
	ErrSessionWrite      = errors.New("agent-session-write-failed")
	ErrStreamInterrupted = errors.New("agent-stream-interrupted")
)

type Loop struct {
	Connection          conn.Connection
	Model, Instructions string
	Tools               []conn.Tool
	MaxSteps            int
	ContextWindow       int
	Execute             func(string, []byte) (string, error)
	ExecuteContext      func(context.Context, string, []byte) (string, error)
	Authorize           func(string, []byte) (decision, source string)
	OnText              func(string) error
	History             []conn.Item
	Log                 *session.Log
	Turn                int
}

func (l Loop) Run(ctx context.Context, user string) (Result, error) {
	if l.MaxSteps <= 0 {
		l.MaxSteps = 50
	}
	items := append(append([]conn.Item(nil), l.History...), conn.Item{Type: conn.UserText, Text: user})
	if l.Log != nil {
		if err := l.Log.Append("user_message", l.Turn, map[string]any{"text": user}); err != nil {
			return Result{}, fmt.Errorf("%w: %w", ErrSessionWrite, err)
		}
	}
	toolNames := make([]string, 0, len(l.Tools))
	for _, tool := range l.Tools {
		toolNames = append(toolNames, tool.Name)
	}
	var result Result
	compacted := false
	for step := 0; step < l.MaxSteps; step++ {
		if !compacted {
			var actions []Compaction
			before := items
			items, actions = Compact(items, 0, estimatedTokens(items), l.ContextWindow)
			var itemSeq []int
			if len(actions) > 0 && l.Log != nil {
				events, warning, err := session.Read(l.Log.Path)
				if err != nil || warning != "" {
					return result, fmt.Errorf("agent-session-invalid: %v %s", err, warning)
				}
				itemSeq = session.ProjectAgent(events, l.Log.Agent()).ItemSeq
				if len(itemSeq) != len(before) {
					return result, fmt.Errorf("agent-session-invalid: projection mismatch")
				}
			}
			if len(actions) > 0 {
				compacted = true
			}
			for _, action := range actions {
				if action.Phase == "summary" {
					prior := make([]conn.Item, 0, len(action.Replaced))
					for _, index := range action.Replaced {
						prior = append(prior, before[index])
					}
					var summary strings.Builder
					var final conn.Event
					err := l.Connection.Stream(ctx, conn.Request{Model: l.Model, Instructions: "Summarize the prior conversation faithfully, including decisions, files, and pending work. Return only the summary.", Items: prior}, func(event conn.Event) error {
						if event.Type == conn.TextDelta {
							summary.WriteString(event.Text)
						}
						if event.Type == conn.Final {
							final = event
						}
						return nil
					})
					if err != nil {
						return result, err
					}
					if final.Status != conn.Completed || summary.Len() == 0 {
						return result, fmt.Errorf("agent-compaction-failed")
					}
					items[0].Text = summary.String()
					action.Summary = summary.String()
					result.Usage.InputTokens += final.Usage.InputTokens
					result.Usage.OutputTokens += final.Usage.OutputTokens
				}
				if l.Log != nil {
					seqs := make([]int, 0, len(action.Replaced))
					markers := map[string]string{}
					for _, index := range action.Replaced {
						seq := itemSeq[index]
						seqs = append(seqs, seq)
						if marker, ok := action.Markers[index]; ok {
							markers[strconv.Itoa(seq)] = marker
						}
					}
					if err := l.Log.Append("compaction", l.Turn, map[string]any{"phase": action.Phase, "replaced_seq": seqs, "summary": action.Summary, "markers": markers}); err != nil {
						return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
					}
				}
			}
		}
		var deltas strings.Builder
		var calls []conn.Event
		var final conn.Event
		err := l.Connection.Stream(ctx, conn.Request{Model: l.Model, Instructions: l.Instructions, Tools: l.Tools, Items: items}, func(event conn.Event) error {
			switch event.Type {
			case conn.TextDelta:
				deltas.WriteString(event.Text)
				if l.OnText != nil {
					return l.OnText(event.Text)
				}
			case conn.ToolCallDone:
				calls = append(calls, event)
			case conn.Final:
				final = event
			}
			return nil
		})
		if err != nil {
			return result, err
		}
		if l.Log != nil {
			responseItems := make([]map[string]any, 0, len(calls)+1)
			if deltas.Len() > 0 {
				responseItems = append(responseItems, map[string]any{"type": "message", "text": deltas.String()})
			}
			for _, call := range calls {
				responseItems = append(responseItems, map[string]any{"type": "tool_call", "call_id": call.CallID, "name": call.Name, "arguments": call.Arguments})
			}
			if err := l.Log.Append("model_response", l.Turn, map[string]any{"status": final.Status, "items": responseItems}); err != nil {
				return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
			}
		}
		result.Steps = step + 1
		result.Text += deltas.String()
		result.Usage.InputTokens += final.Usage.InputTokens
		result.Usage.OutputTokens += final.Usage.OutputTokens
		result.ToolCalls += len(calls)
		if final.Status == conn.Incomplete {
			if l.Log != nil {
				ids := make([]string, 0, len(calls))
				for _, call := range calls {
					ids = append(ids, call.CallID)
				}
				if err := l.Log.Append("tool_calls_rejected", l.Turn, map[string]any{"call_ids": ids, "reason": "incomplete_response"}); err != nil {
					return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
				}
			}
			result.Rejected += len(calls)
			if len(calls) == 0 {
				return result, nil
			}
			if deltas.Len() > 0 {
				items = append(items, conn.Item{Type: conn.AssistantText, Text: deltas.String()})
			}
			for _, call := range calls {
				items = append(items, conn.Item{Type: conn.ToolResult, CallID: call.CallID, Output: "rejected", IsError: true})
			}
			continue
		}
		if final.Status == conn.Failed {
			return result, fmt.Errorf("agent-model-failed: %s", final.ErrorCode)
		}
		if final.Status != conn.Completed {
			return result, ErrStreamInterrupted
		}
		if deltas.Len() > 0 {
			items = append(items, conn.Item{Type: conn.AssistantText, Text: deltas.String()})
		}
		if len(calls) == 0 {
			return result, nil
		}
		for _, call := range calls {
			decision, source := "approved", "policy"
			if !offered(toolNames, call.Name) {
				decision = "refused" // FR-009: a tool the model was not offered, or invented, never runs.
			} else if l.Authorize != nil {
				decision, source = l.Authorize(call.Name, call.Arguments)
			}
			if l.Log != nil {
				if err := l.Log.Append("approval", l.Turn, map[string]any{"call_id": call.CallID, "decision": decision, "source": source}); err != nil {
					return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
				}
			}
			if decision == "refused" {
				result.Rejected++
				if l.Log != nil {
					if err := l.Log.Append("tool_call_finished", l.Turn, map[string]any{"call_id": call.CallID, "status": "refused", "output": "refused"}); err != nil {
						return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
					}
				}
				items = append(items, conn.Item{Type: conn.ToolCall, CallID: call.CallID, Name: call.Name, Arguments: call.Arguments}, conn.Item{Type: conn.ToolResult, CallID: call.CallID, Output: "refused", IsError: true})
				continue
			}
			if l.Log != nil {
				if err := l.Log.Append("tool_call_started", l.Turn, map[string]any{"call_id": call.CallID, "name": call.Name, "input": call.Arguments}); err != nil {
					return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
				}
			}
			args := call.Arguments
			if len(args) == 0 {
				args = []byte(`{}`)
			}
			output := ""
			var toolErr error
			if l.ExecuteContext != nil {
				output, toolErr = l.ExecuteContext(ctx, call.Name, args)
			} else if l.Execute != nil {
				output, toolErr = l.Execute(call.Name, args)
			}
			if toolErr != nil {
				// Keep what the tool printed: a failing test's output is what the model needs to fix it.
				output = strings.TrimSpace(strings.TrimRight(output, "\n") + "\n" + toolErr.Error())
				result.Failed++
			}
			if l.Log != nil {
				if err := l.Log.Append("tool_call_finished", l.Turn, map[string]any{"call_id": call.CallID, "status": map[bool]string{true: "failed", false: "succeeded"}[toolErr != nil], "output": output}); err != nil {
					return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
				}
			}
			items = append(items, conn.Item{Type: conn.ToolCall, CallID: call.CallID, Name: call.Name, Arguments: args}, conn.Item{Type: conn.ToolResult, CallID: call.CallID, Output: output, IsError: toolErr != nil})
			if err := ctx.Err(); err != nil {
				return result, err
			}
		}
	}
	return result, ErrMaxSteps
}
func estimatedTokens(items []conn.Item) int {
	bytes := 0
	for _, item := range items {
		bytes += len(item.Text) + len(item.Output) + len(item.Arguments) + len(item.CallID) + len(item.Name) + 16
	}
	return bytes / 4
}
func ToolArguments(event conn.Event) map[string]any {
	var value map[string]any
	_ = json.Unmarshal(event.Arguments, &value)
	return value
}
