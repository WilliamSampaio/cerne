package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"strconv"
	"strings"
	"sync"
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
	Role                string // names the role in an error about its effort
	Effort              string // default, low, medium or high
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
	// Scheduler, when set, limits how many agents of the session work at once.
	Scheduler *Scheduler
	// Finished, when set, ends the run as soon as it reports true (a team delivered). If the model stops
	// before that, Reminder is sent once as a user message.
	Finished func() bool
	// OnUsage, when set, hears the usage of every model response (spec 038 budget).
	OnUsage  func(conn.Usage)
	Reminder string
	// CompactNow compacts the history before this run whatever its size, as /compact asks (spec 043).
	CompactNow bool
	// Warn, when set, hears that a request failed and will be sent again.
	Warn func(string)
	// Skill, when set, goes to the model with this run's message (spec 044).
	Skill *session.SkillUse
}

type callIDKey struct{}

// callID is the id of the tool call being executed, for tools that record it (delegate).
func callID(ctx context.Context) string {
	id, _ := ctx.Value(callIDKey{}).(string)
	return id
}

func (l Loop) Run(ctx context.Context, user string) (Result, error) {
	if l.MaxSteps <= 0 {
		l.MaxSteps = 50
	}
	items := append(append([]conn.Item(nil), l.History...), conn.Item{Type: conn.UserText, Text: session.UserText(l.Skill, user)})
	if l.Log != nil {
		message := map[string]any{"text": user}
		if l.Skill != nil {
			message["skill"] = l.Skill
		}
		if err := l.Log.Append("user_message", l.Turn, message); err != nil {
			return Result{}, fmt.Errorf("%w: %w", ErrSessionWrite, err)
		}
	}
	holding := false
	if l.Scheduler != nil {
		if err := l.Scheduler.Acquire(ctx); err != nil {
			return Result{}, err
		}
		holding = true
		defer func() {
			if holding {
				l.Scheduler.Release()
			}
		}()
	}
	toolNames := make([]string, 0, len(l.Tools))
	for _, tool := range l.Tools {
		toolNames = append(toolNames, tool.Name)
	}
	var result Result
	compacted, reminded := false, false
	for step := 0; step < l.MaxSteps; step++ {
		if !compacted {
			var actions []Compaction
			before := items
			window, estimate := l.ContextWindow, estimatedTokens(items)
			if l.CompactNow {
				window, estimate = forcedWindow, max(estimate, 2)
			}
			items, actions = Compact(items, 0, estimate, window)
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
				// The history changed: drop every reasoning block, the edit Anthropic still accepts (spec 040).
				items = withoutReasoning(items)
			}
			for _, action := range actions {
				if action.Phase == "summary" {
					prior := make([]conn.Item, 0, len(action.Replaced))
					for _, index := range action.Replaced {
						prior = append(prior, before[index])
					}
					var summary strings.Builder
					var final conn.Event
					err := l.stream(ctx, conn.Request{Model: l.Model, Instructions: "Summarize the prior conversation faithfully, including decisions, files, and pending work. Return only the summary.", Items: withoutReasoning(prior)}, func(event conn.Event) error {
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
					result.Usage.Add(final.Usage)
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
		var reasoning []conn.Item
		var final conn.Event
		effort := l.Effort
		if effort == rolemodels.DefaultEffort {
			effort = ""
		}
		err := l.stream(ctx, conn.Request{Model: l.Model, Effort: effort, Instructions: l.Instructions, Tools: l.Tools, Items: items}, func(event conn.Event) error {
			switch event.Type {
			case conn.TextDelta:
				deltas.WriteString(event.Text)
				if l.OnText != nil {
					return l.OnText(event.Text)
				}
			case conn.ToolCallDone:
				calls = append(calls, event)
			case conn.ReasoningDone:
				reasoning = append(reasoning, conn.Item{Type: conn.Reasoning, Raw: event.Raw})
			case conn.Final:
				final = event
			}
			return nil
		})
		if effort != "" && conn.IsCategory(err, conn.BadRequest) {
			return result, fmt.Errorf("%w (role %s asks %s for effort %s; if the model refuses it, choose another effort)", err, l.Role, l.Model, effort)
		}
		if err != nil {
			return result, err
		}
		if l.Log != nil {
			responseItems := make([]map[string]any, 0, len(reasoning)+len(calls)+1)
			for _, item := range reasoning {
				responseItems = append(responseItems, map[string]any{"type": "reasoning", "raw": item.Raw})
			}
			if deltas.Len() > 0 {
				responseItems = append(responseItems, map[string]any{"type": "message", "text": deltas.String()})
			}
			for _, call := range calls {
				responseItems = append(responseItems, map[string]any{"type": "tool_call", "call_id": call.CallID, "name": call.Name, "arguments": call.Arguments})
			}
			if err := l.Log.Append("model_response", l.Turn, map[string]any{"status": final.Status, "items": responseItems, "usage": final.Usage}); err != nil {
				return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
			}
		}
		result.Steps = step + 1
		result.Text += deltas.String()
		result.Usage.Add(final.Usage)
		if l.OnUsage != nil {
			l.OnUsage(final.Usage)
		}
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
			items = append(items, reasoning...)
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
		items = append(items, reasoning...)
		if deltas.Len() > 0 {
			items = append(items, conn.Item{Type: conn.AssistantText, Text: deltas.String()})
		}
		if len(calls) == 0 {
			if l.Finished == nil || l.Finished() || l.Reminder == "" || reminded {
				return result, nil
			}
			// The agent stopped without the result its caller needs: ask once (spec 037, FR-012).
			reminded = true
			items = append(items, conn.Item{Type: conn.UserText, Text: l.Reminder})
			if l.Log != nil {
				if err := l.Log.Append("user_message", l.Turn, map[string]any{"text": l.Reminder}); err != nil {
					return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
				}
			}
			continue
		}
		type outcome struct {
			args, status, output string
			err, logErr          error
		}
		outcomes := make([]outcome, len(calls))
		var running sync.WaitGroup
		waitingForSubagents := false
		for i, call := range calls {
			args := call.Arguments
			if len(args) == 0 {
				args = []byte(`{}`)
			}
			decision, source := "approved", "policy"
			if !offered(toolNames, call.Name) {
				decision = "refused" // FR-009: a tool the model was not offered, or invented, never runs.
			} else if l.Authorize != nil {
				decision, source = l.Authorize(call.Name, call.Arguments)
			}
			if l.Log != nil {
				if err := l.Log.Append("approval", l.Turn, map[string]any{"call_id": call.CallID, "decision": decision, "source": source}); err != nil {
					running.Wait()
					return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
				}
			}
			if decision == "refused" {
				outcomes[i] = outcome{status: "refused", output: "refused"}
				if l.Log != nil {
					outcomes[i].logErr = l.Log.Append("tool_call_finished", l.Turn, map[string]any{"call_id": call.CallID, "status": "refused", "output": "refused"})
				}
				continue
			}
			if l.Log != nil {
				if err := l.Log.Append("tool_call_started", l.Turn, map[string]any{"call_id": call.CallID, "name": call.Name, "input": args}); err != nil {
					running.Wait()
					return result, fmt.Errorf("%w: %w", ErrSessionWrite, err)
				}
			}
			run := func(o *outcome, call conn.Event) {
				o.args, o.status = string(args), "succeeded"
				callCtx := context.WithValue(ctx, callIDKey{}, call.CallID)
				if l.ExecuteContext != nil {
					o.output, o.err = l.ExecuteContext(callCtx, call.Name, args)
				} else if l.Execute != nil {
					o.output, o.err = l.Execute(call.Name, args)
				}
				if o.err != nil {
					// Keep what the tool printed: a failing test's output is what the model needs to fix it.
					o.output, o.status = strings.TrimSpace(strings.TrimRight(o.output, "\n")+"\n"+o.err.Error()), "failed"
				}
				if l.Log != nil {
					o.logErr = l.Log.Append("tool_call_finished", l.Turn, map[string]any{"call_id": call.CallID, "status": o.status, "output": o.output})
				}
			}
			if call.Name == DelegateTool {
				// Subagents of one response run in parallel; this agent gives its slot back while it waits (FR-014).
				if !waitingForSubagents && holding {
					l.Scheduler.Release()
					holding = false
				}
				waitingForSubagents = true
				running.Add(1)
				go func(o *outcome, call conn.Event) {
					defer running.Done()
					run(o, call)
				}(&outcomes[i], call)
				continue
			}
			run(&outcomes[i], call)
			if ctx.Err() != nil {
				break
			}
		}
		running.Wait()
		if waitingForSubagents && l.Scheduler != nil {
			if err := l.Scheduler.Acquire(ctx); err != nil {
				return result, err
			}
			holding = true
		}
		// All calls of the response, then all results: the order the session log projects (and Anthropic needs).
		var results []conn.Item
		for i, call := range calls {
			o := outcomes[i]
			if o.logErr != nil {
				return result, fmt.Errorf("%w: %w", ErrSessionWrite, o.logErr)
			}
			switch o.status {
			case "":
				continue // not started: the turn was cancelled first
			case "refused":
				result.Rejected++
				items = append(items, conn.Item{Type: conn.ToolCall, CallID: call.CallID, Name: call.Name, Arguments: call.Arguments})
				results = append(results, conn.Item{Type: conn.ToolResult, CallID: call.CallID, Output: "refused", IsError: true})
				continue
			case "failed":
				result.Failed++
			}
			items = append(items, conn.Item{Type: conn.ToolCall, CallID: call.CallID, Name: call.Name, Arguments: []byte(o.args)})
			results = append(results, conn.Item{Type: conn.ToolResult, CallID: call.CallID, Output: o.output, IsError: o.err != nil})
		}
		items = append(items, results...)
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if l.Finished != nil && l.Finished() {
			return result, nil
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

func withoutReasoning(items []conn.Item) []conn.Item {
	kept := make([]conn.Item, 0, len(items))
	for _, item := range items {
		if item.Type != conn.Reasoning {
			kept = append(kept, item)
		}
	}
	return kept
}
