package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

// DelegateTool hands part of the work to a subagent with another role (spec 036, FR-011).
const DelegateTool = "delegate"

const maxDelegateResult = 8 << 10

var delegateDefinition = conn.Tool{Name: DelegateTool, Description: "Hand a well-scoped task to a subagent with another role and get its result. The subagent does not see this conversation: put everything it needs in the task. Calls in the same response run in parallel.",
	Schema: json.RawMessage(`{"type":"object","properties":{"role":{"type":"string","description":"Role name, for example explorer or reviewer"},"task":{"type":"string"},"access":{"type":"string","enum":["","read","run","write"],"description":"Optional lower access for the subagent; empty keeps the role's"}},"required":["role","task"]}`)}

func (r *Runtime) delegate(ctx context.Context, parent Agent, arguments []byte) (string, error) {
	var input struct{ Role, Task, Access string }
	if err := json.Unmarshal(arguments, &input); err != nil {
		return "", err
	}
	if parent.Depth >= r.Limits.MaxDepth {
		return "", fmt.Errorf("delegation refused: the depth limit is %d", r.Limits.MaxDepth)
	}
	if _, ok := accessRank[input.Access]; input.Access != "" && !ok {
		return "", fmt.Errorf("access must be read, run or write")
	}
	if strings.TrimSpace(input.Task) == "" {
		return "", fmt.Errorf("task is required")
	}
	role, ok := r.Roles.Find(input.Role)
	if !ok {
		return "", fmt.Errorf("role %q not found", input.Role)
	}
	r.mu.Lock()
	r.created++
	id := fmt.Sprintf("a%d", r.SubagentsBefore+r.created)
	r.mu.Unlock()
	child := Agent{ID: id, Role: role.Name, Depth: parent.Depth + 1, Access: EffectiveAccess(role.Access, parent.Access, input.Access)}
	model := r.Model(role.Model)
	loop := r.Prepare(child, role, model)
	if err := loop.Log.Append("subagent_started", 0, map[string]any{"parent": parent.ID, "call_id": callID(ctx), "role": role.Name, "role_origin": role.Origin, "depth": child.Depth, "access": child.Access, "model": model, "instructions": loop.Instructions, "tools": loop.Tools, "task": input.Task}); err != nil {
		return "", fmt.Errorf("%w: %w", ErrSessionWrite, err)
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(r.Limits.SubagentTimeoutS)*time.Second)
	defer cancel()
	result, err := loop.Run(runCtx, input.Task)
	status, code := "completed", ""
	switch {
	case err == nil:
	case errors.Is(err, ErrMaxSteps):
		status = "max_steps"
	case ctx.Err() != nil:
		status = "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		status = "timed_out"
	default:
		status, code = "failed", ErrorCode(err)
	}
	finished := map[string]any{"status": status, "final_text": result.Text, "usage": result.Usage}
	if code != "" {
		finished["error_code"] = code
	}
	if err := loop.Log.Append("subagent_finished", 0, finished); err != nil {
		return "", fmt.Errorf("%w: %w", ErrSessionWrite, err)
	}
	r.mu.Lock()
	r.subagents.total++
	if status != "completed" {
		r.subagents.failed++
	}
	r.usage.InputTokens += result.Usage.InputTokens
	r.usage.OutputTokens += result.Usage.OutputTokens
	r.mu.Unlock()
	report := fmt.Sprintf("subagent %s (%s) status: %s\naccess: %s", id, role.Name, status, child.Access)
	if requested := EffectiveAccess(role.Access, input.Access); child.Access != requested {
		report += fmt.Sprintf(" (reduced from %s to your own access)", requested)
	}
	report += fmt.Sprintf("\nusage: %d input, %d output tokens\n\n%s", result.Usage.InputTokens, result.Usage.OutputTokens, cut(result.Text))
	if status != "completed" {
		return report, fmt.Errorf("subagent %s", status)
	}
	return report, nil
}

// cut keeps the start and the end of a long result, so the caller sees the conclusion (FR-016).
func cut(text string) string {
	if len(text) <= maxDelegateResult {
		return text
	}
	const marker = "\n[result truncated; the full text is in the session log]\n"
	half := (maxDelegateResult - len(marker)) / 2
	return strings.ToValidUTF8(text[:half], "") + marker + strings.ToValidUTF8(text[len(text)-half:], "")
}
