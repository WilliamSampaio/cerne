package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

// DelegateTool hands part of the work to a subagent with another role (spec 036, FR-011).
const DelegateTool = "delegate"

const maxDelegateResult = 8 << 10

var delegateDefinition = conn.Tool{Name: DelegateTool, Description: "Hand a well-scoped task to a subagent with another role and get its result. The subagent does not see this conversation: put everything it needs in the task. Calls in the same response run in parallel.",
	Schema: json.RawMessage(`{"type":"object","properties":{"role":{"type":"string","description":"Role name, for example explorer or reviewer; empty when team is given"},"team":{"type":"string","description":"Team name instead of a role; empty when role is given"},"task":{"type":"string"},"criteria":{"type":"array","items":{"type":"string"},"description":"Acceptance criteria for a team; empty for a role"},"inputs":{"type":"array","items":{"type":"string"},"description":"Extra inputs for a team"},"access":{"type":"string","enum":["","read","run","write"],"description":"Optional lower access; empty keeps the role's"}},"required":["role","task"]}`)}

func (r *Runtime) delegate(ctx context.Context, parent Agent, arguments []byte) (string, error) {
	var input struct {
		Role, Team, Task, Access string
		Criteria, Inputs         []string
	}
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
	if (input.Role == "") == (input.Team == "") {
		return "", fmt.Errorf("give either role or team")
	}
	if input.Team != "" {
		if parent.team != nil {
			return "", fmt.Errorf("a team member cannot call another team")
		}
		team, ok := r.Teams.Find(input.Team)
		if !ok {
			return "", fmt.Errorf("team %q not found", input.Team)
		}
		caller := parent
		caller.Access = EffectiveAccess(parent.Access, input.Access)
		result, err := r.runTeam(ctx, caller, team, teams.Task{Goal: input.Task, AcceptanceCriteria: nonNil(input.Criteria), Inputs: nonNil(input.Inputs)}, false, rolemodels.Binding{}, callID(ctx))
		if err != nil {
			return "", err
		}
		data, _ := json.Marshal(map[string]any{"team": team.Name, "task": result.Task, "delivery": result.Delivery, "attempts": result.Attempts})
		if result.Delivery.Status == "failed" {
			return cut(string(data)), fmt.Errorf("team %s failed", team.Name)
		}
		return cut(string(data)), nil
	}
	if parent.team != nil && !slices.Contains(parent.team.team.Roles, input.Role) {
		return "", fmt.Errorf("role %q is not in team %s; use one of: %s", input.Role, parent.team.team.Name, strings.Join(parent.team.team.Roles, ", "))
	}
	role, ok := r.Roles.Find(input.Role)
	if !ok {
		return "", fmt.Errorf("role %q not found", input.Role)
	}
	run := r.runSubagent(ctx, parent, role, input.Access, input.Task, subagent{team: parent.team})
	if run.err != nil {
		return "", run.err
	}
	report := fmt.Sprintf("subagent %s (%s) status: %s\naccess: %s", run.agent.ID, role.Name, run.status, run.agent.Access)
	if requested := EffectiveAccess(role.Access, input.Access); run.agent.Access != requested {
		report += fmt.Sprintf(" (reduced from %s to your own access)", requested)
	}
	report += fmt.Sprintf("\nusage: %d input, %d output tokens\n\n%s", run.result.Usage.InputTokens, run.result.Usage.OutputTokens, cut(run.result.Text))
	if run.status != "completed" {
		return report, fmt.Errorf("subagent %s", run.status)
	}
	return report, nil
}

// subagent says how a subagent takes part in a team, if it does.
type subagent struct {
	team   *teamRun
	leads  bool // may delegate, only to the team's roles
	closes bool // gets deliver
	step   int  // script step, from 1; 0 when not a step
}

type subagentRun struct {
	agent  Agent
	result Result
	status string
	err    error // the run could not even start or be recorded
}

// runSubagent runs one subagent one level below parent and records its start and end.
func (r *Runtime) runSubagent(ctx context.Context, parent Agent, role roles.Role, access, task string, in subagent) subagentRun {
	if err := r.RequireModels(ctx, role.Name); err != nil {
		return subagentRun{agent: Agent{ID: parent.ID}, err: err}
	}
	model, err := r.Model(role.Name)
	if err != nil {
		return subagentRun{agent: Agent{ID: parent.ID}, err: err}
	}
	r.mu.Lock()
	r.created++
	id := fmt.Sprintf("a%d", r.SubagentsBefore+r.created)
	r.mu.Unlock()
	child := Agent{ID: id, Role: role.Name, Depth: parent.Depth + 1, Access: EffectiveAccess(role.Access, parent.Access, access), team: in.team, leads: in.leads, closes: in.closes}
	if in.team != nil {
		role.Skills = union(role.Skills, in.team.team.Skills)
	}
	loop := r.Prepare(child, role, model)
	started := map[string]any{"parent": parent.ID, "call_id": callID(ctx), "role": role.Name, "role_origin": role.Origin, "depth": child.Depth, "access": child.Access, "provider": conn.ProviderOf(model.Model), "model": model.Model, "effort": model.Effort, "instructions": loop.Instructions, "tools": loop.Tools, "task": task}
	if in.step > 0 {
		started["step"] = in.step
	}
	if err := loop.Log.Append("subagent_started", 0, started); err != nil {
		return subagentRun{agent: child, err: fmt.Errorf("%w: %w", ErrSessionWrite, err)}
	}
	label := fmt.Sprintf("[%s · %s · level %d]", child.ID, role.Name, child.Depth)
	if in.step > 0 {
		label += fmt.Sprintf(" step %d of %d", in.step, len(in.team.team.Steps))
	}
	if r.Notice != nil {
		r.Notice(label + " started")
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(r.Limits.SubagentTimeoutS)*time.Second)
	defer cancel()
	result, err := loop.Run(runCtx, task)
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
		return subagentRun{agent: child, err: fmt.Errorf("%w: %w", ErrSessionWrite, err)}
	}
	if r.Notice != nil {
		r.Notice(label + " " + status)
	}
	r.mu.Lock()
	r.subagents.total++
	if status != "completed" {
		r.subagents.failed++
	}
	r.usage.Add(result.Usage)
	r.mu.Unlock()
	return subagentRun{agent: child, result: result, status: status}
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func union(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, item := range b {
		if !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	return out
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
