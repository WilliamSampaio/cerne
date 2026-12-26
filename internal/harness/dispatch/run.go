package dispatch

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

// Choices are the answers each pause accepts (contracts/cli.md). blocked takes an answer and budget a new limit as
// the decision's Value.
var Choices = map[string][]string{
	"returns_limit":     {"more", "accept", "stop"},
	"failed_twice":      {"retry", "skip", "stop"},
	"blocked":           {"answer", "stop"},
	"budget":            {"increase", "stop"},
	"approval":          {"approve", "refuse"},
	"interrupted_write": {"retry", "stop"},
}

// Runner runs one flow in a session.
type Runner struct {
	Runtime *agent.Runtime
	Log     *session.Log // the main agent's view
	Teams   teams.Set
	Options Options
	// Access, when set, gives a role's access, so the steps that write are found again after an amendment.
	Access func(role string) string
	// Approve lists steps approved by --approve, also on resume.
	Approve []string
	// Ask asks the person to decide a pause; nil without a terminal, so the flow ends paused. It returns false when
	// the question was cancelled.
	Ask func(b board.Board) (board.Decision, bool)
	// CEO, when set, sees a pause before the person and may settle it (spec 039, FR-021); false hands it on.
	CEO func(ctx context.Context, b board.Board) (board.Decision, bool)
	// Settle, when set, waits before the flow finishes, for a CEO turn that may still amend it (spec 039, FR-022).
	Settle func()
	// OnChange hears every change of the board, to draw it.
	OnChange func(board.Board)
	// Stop, when it receives, stops the flow and cancels the running tasks (/stop).
	Stop <-chan struct{}
}

type finished struct {
	taskID string
	result agent.TeamResult
	err    error
}

// Run starts or continues the flow recorded in the log and returns the board when the flow finishes or pauses
// without a terminal. A cancelled ctx (Ctrl-C) returns ctx.Err() and records no task state; the next Run marks the
// tasks that were running as interrupted (FR-021).
func (r *Runner) Run(ctx context.Context) (board.Board, error) {
	b, err := r.project()
	if err != nil {
		return b, err
	}
	for _, task := range b.Running() {
		if err := r.state(task.ID, task.State, "interrupted", ""); err != nil {
			return b, err
		}
	}
	var (
		mu       sync.Mutex
		used     = b.Used
		budgetCh = make(chan struct{}, 1)
		done     = make(chan finished, 30) // a flow has at most 30 steps, so a task never blocks after the loop returns
		cancels  = map[string]context.CancelFunc{}
		why      = map[string]string{} // task id → why the loop cancelled it
	)
	limit := func() int { mu.Lock(); defer mu.Unlock(); return b.Limits.Budget }
	previous := r.Runtime.OnUsage // T007a: chained, so whoever listened before still hears
	r.Runtime.OnUsage = func(agent string, usage conn.Usage) {
		if previous != nil {
			previous(agent, usage)
		}
		mu.Lock()
		used += usage.InputTokens + usage.OutputTokens
		over := b.Limits.Budget > 0 && used >= b.Limits.Budget
		mu.Unlock()
		if over {
			select {
			case budgetCh <- struct{}{}:
			default:
			}
		}
	}
	defer func() { r.Runtime.OnUsage = previous }()
	cancelAll := func(reason string) {
		for id, cancel := range cancels {
			why[id] = reason
			cancel()
		}
	}
	defer cancelAll("")
	settled := false
	for {
		mu.Lock()
		b, err = r.project()
		used = b.Used
		mu.Unlock()
		if err != nil {
			return b, err
		}
		if b.Finished != "" {
			return b, nil
		}
		options := r.Options
		if r.Access != nil {
			options.Write = WriteSteps(b.Flow, b.Bindings, r.Teams, r.Access)
		}
		actions := Next(b, options)
		if len(actions) == 1 && actions[0].Kind == "finish" && r.Settle != nil && !settled {
			settled = true
			r.Settle() // a CEO turn may still add steps; look again after it
			continue
		}
		settled = false
		if len(actions) > 0 {
			for _, action := range actions {
				if err := r.apply(ctx, b, action, done, cancels); err != nil {
					return b, err
				}
			}
			continue
		}
		running := b.Running()
		if b.Pause != nil && len(running) == 0 {
			decision, ok := r.flagDecision(b)
			if !ok && r.CEO != nil {
				decision, ok = r.CEO(ctx, b)
				if ctx.Err() != nil {
					return b, ctx.Err()
				}
			}
			if !ok {
				if r.Ask == nil {
					return b, nil
				}
				if decision, ok = r.Ask(b); !ok {
					if ctx.Err() != nil {
						return b, ctx.Err()
					}
					return b, errors.New("the question was not answered")
				}
			}
			if err := r.decide(b, decision); err != nil {
				return b, err
			}
			continue
		}
		if len(running) == 0 {
			return b, fmt.Errorf("the flow is stuck: no task can start and nothing waits for the person")
		}
		select {
		case result := <-done:
			delete(cancels, result.taskID)
			reason := why[result.taskID]
			delete(why, result.taskID)
			if err := r.record(ctx, result, reason); err != nil {
				return b, err
			}
		case <-budgetCh:
			if limit() > 0 {
				cancelAll("budget")
			}
		case <-r.Stop:
			if err := r.add("flow_decision", map[string]any{"reason": "user", "choice": "stop", "source": "user"}); err != nil {
				return b, err
			}
			cancelAll("stopped")
		case <-ctx.Done():
			return b, ctx.Err()
		}
	}
}

func (r *Runner) project() (board.Board, error) {
	events, _, err := session.Read(r.Log.Path) // shortcut: rereads the log each step; fine for flows of tens of tasks
	if err != nil {
		return board.Board{}, err
	}
	return board.Project(events), nil
}

func (r *Runner) add(kind string, data map[string]any) error {
	if err := r.Log.Append(kind, 0, data); err != nil {
		return fmt.Errorf("%w: %w", agent.ErrSessionWrite, err)
	}
	if r.OnChange != nil {
		if b, err := r.project(); err == nil {
			r.OnChange(b)
		}
	}
	return nil
}

func (r *Runner) state(taskID, from, to, reason string) error {
	data := map[string]any{"task_id": taskID, "from": from, "to": to}
	if reason != "" {
		data["reason"] = reason
	}
	return r.add("task_state", data)
}

func (r *Runner) apply(ctx context.Context, b board.Board, action Action, done chan<- finished, cancels map[string]context.CancelFunc) error {
	switch action.Kind {
	case "create":
		step, _ := b.Flow.Step(action.Step)
		attempt := 1
		if t := b.Latest(action.Step); t != nil {
			attempt = t.Attempt + 1
		}
		data := map[string]any{"task_id": action.TaskID, "step": action.Step, "attempt": attempt, "team": b.Bindings[step.Requires], "inputs": nonNil(action.Inputs), "reason": action.Reason}
		if action.From != "" {
			data["from"] = action.From
		}
		return r.add("task_created", data)
	case "state":
		return r.state(action.TaskID, b.Task(action.TaskID).State, action.To, action.Reason)
	case "start":
		task := b.Task(action.TaskID)
		step, _ := b.Flow.Step(task.Step)
		team, ok := r.Teams.Find(task.Team)
		if !ok {
			return fmt.Errorf("team %s of step %s no longer exists", task.Team, task.Step)
		}
		if err := r.state(task.ID, task.State, "running", ""); err != nil {
			return err
		}
		taskCtx, cancel := context.WithCancel(ctx)
		cancels[task.ID] = cancel
		goal := fmt.Sprintf("%s\n\nThis step (%s): %s", b.Goal, step.ID, step.Deliverable)
		go func() {
			result, err := r.Runtime.RunTeamAs(taskCtx, team, teams.Task{Goal: goal, AcceptanceCriteria: []string{step.Deliverable}, Inputs: nonNil(task.Inputs)}, task.ID)
			done <- finished{taskID: task.ID, result: result, err: err}
		}()
		return nil
	case "pause":
		data := map[string]any{"reason": action.Reason}
		if action.TaskID != "" {
			data["task_id"] = action.TaskID
		}
		return r.add("flow_paused", data)
	case "warn":
		return r.add("budget_warning", map[string]any{"used": b.Used, "limit": b.Limits.Budget})
	case "finish":
		final := []map[string]string{}
		for _, id := range action.Final {
			final = append(final, map[string]string{"step": b.Task(id).Step, "task_id": id})
		}
		return r.add("flow_finished", map[string]any{"status": action.Reason, "final": final})
	}
	return fmt.Errorf("unknown action %s", action.Kind)
}

// record writes a task's end: its delivery and state, or cancelled when the loop cut it off. Ctrl-C records nothing.
func (r *Runner) record(ctx context.Context, result finished, reason string) error {
	if ctx.Err() != nil {
		return nil
	}
	if reason != "" {
		return r.state(result.taskID, "running", "cancelled", reason)
	}
	delivery := result.result.Delivery
	if result.err != nil {
		if errors.Is(result.err, agent.ErrSessionWrite) {
			return result.err
		}
		delivery = teams.Delivery{Status: "failed", Summary: "The team could not run: " + result.err.Error(), Artifacts: []string{}, Evidence: []string{}, OpenItems: []string{}}
	}
	b, err := r.project()
	if err != nil {
		return err
	}
	if err := r.add("task_delivered", map[string]any{"task_id": result.taskID, "delivery": delivery, "tokens": b.Task(result.taskID).Tokens}); err != nil {
		return err
	}
	return r.state(result.taskID, "running", delivery.Status, "")
}

// flagDecision answers a pause from the command line: --approve for an approval, --retry-interrupted for an
// interrupted write.
func (r *Runner) flagDecision(b board.Board) (board.Decision, bool) {
	task := b.Task(b.Pause.TaskID)
	switch {
	case b.Pause.Reason == "approval" && task != nil && slices.Contains(r.Approve, task.Step):
		return board.Decision{Reason: "approval", Choice: "approve", Source: "flag", TaskID: task.ID}, true
	case b.Pause.Reason == "interrupted_write" && r.Options.RetryInterrupted:
		return board.Decision{Reason: "interrupted_write", Choice: "retry", Source: "flag", TaskID: b.Pause.TaskID}, true
	}
	return board.Decision{}, false
}

// decide records the person's decision and what it changes at once (contracts/flow.md, estados).
func (r *Runner) decide(b board.Board, decision board.Decision) error {
	if b.Pause == nil || decision.Reason != b.Pause.Reason {
		return fmt.Errorf("the decision answers %s, but the flow waits on something else", decision.Reason)
	}
	if !slices.Contains(Choices[decision.Reason], decision.Choice) {
		return fmt.Errorf("%s is not an answer to %s", decision.Choice, decision.Reason)
	}
	data := map[string]any{"reason": decision.Reason, "choice": decision.Choice, "source": decision.Source}
	if decision.TaskID != "" {
		data["task_id"] = decision.TaskID
	}
	if decision.Value != "" {
		data["value"] = decision.Value
	}
	if decision.DecisionID != "" {
		data["decision_id"] = decision.DecisionID
	}
	if err := r.add("flow_decision", data); err != nil {
		return err
	}
	task := b.Task(decision.TaskID)
	switch decision.Choice {
	case "accept":
		return r.state(task.ID, task.State, "completed", "accepted")
	case "skip":
		return r.state(task.ID, task.State, "cancelled", "skipped")
	case "refuse":
		return r.state(task.ID, task.State, "cancelled", "refused")
	case "retry", "answer":
		if decision.Reason == "interrupted_write" {
			return nil // Next retries it
		}
		inputs := slices.Clone(task.Inputs)
		reason := "retry"
		if decision.Choice == "answer" {
			from := "the person"
			if decision.Source == "ceo" {
				from = "the CEO"
			}
			inputs, reason = append(inputs, "Answer from "+from+": "+decision.Value), "answer"
		}
		return r.add("task_created", map[string]any{"task_id": board.TaskID(task.Step, task.Attempt+1), "step": task.Step, "attempt": task.Attempt + 1, "team": task.Team, "inputs": nonNil(inputs), "reason": reason})
	}
	return nil
}

// WriteSteps marks the steps whose bound team has a member that can run commands or edit (contracts/flow.md).
func WriteSteps(flow flows.Flow, bindings map[string]string, set teams.Set, access func(role string) string) map[string]bool {
	write := map[string]bool{}
	for _, step := range flow.Steps {
		team, _ := set.Find(bindings[step.Requires])
		for _, member := range team.Members() {
			if level := access(member); level == "run" || level == "write" {
				write[step.ID] = true
			}
		}
	}
	return write
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
