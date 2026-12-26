// Package dispatch runs a flow: Next decides from the board, and the loop writes what Next decided and runs the
// tasks (spec 038, FR-010). Next never reads text; it goes by states and delivery statuses.
package dispatch

import (
	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
)

// Action is one thing the loop must do.
type Action struct {
	Kind   string   // create, state, start, pause, finish, warn
	Step   string   // create
	TaskID string   // state, start, pause; for create, the id of the new task
	From   string   // create with reason return: the task that sent the work back
	To     string   // state
	Reason string   // create, state, pause, finish (the status)
	Inputs []string // create
	Final  []string // finish: the task ids whose deliveries make the result
}

// Options are what Next needs beyond the board.
type Options struct {
	Write            map[string]bool // steps whose team can run commands or edit (contracts/flow.md)
	RetryInterrupted bool            // --retry-interrupted
}

// Next returns the next actions. The loop applies them, projects the board again and calls Next until it returns
// nothing; then it waits for a running task.
func Next(b board.Board, options Options) []Action {
	if !b.Started || b.Finished != "" || b.Pause != nil {
		return nil
	}
	running := b.Running()
	if stopping(b) {
		var actions []Action
		for _, task := range b.Tasks {
			if task.State == "ready" || task.State == "awaiting_approval" {
				actions = append(actions, Action{Kind: "state", TaskID: task.ID, To: "cancelled", Reason: "stopped"})
			}
		}
		if len(actions) == 0 && len(running) == 0 {
			actions = append(actions, Action{Kind: "finish", Reason: "stopped", Final: final(b)})
		}
		return actions
	}
	var actions []Action
	limit := b.Limits.Budget
	overBudget := limit > 0 && b.Used >= limit
	if limit > 0 && !b.Warned && b.Used*5 >= limit*4 {
		actions = append(actions, Action{Kind: "warn"})
	}
	writing := false
	for _, task := range running {
		writing = writing || options.Write[task.Step]
	}
	pause := func(reason, taskID string) []Action {
		return append(actions, Action{Kind: "pause", Reason: reason, TaskID: taskID})
	}
	for _, step := range b.Flow.Steps {
		t := b.Latest(step.ID)
		switch {
		case t == nil || t.State == "completed" || t.State == "returned" && returnHandled(&b, step, t):
			// A step runs when its dependencies have completed and it has no task yet, or its task is older than a
			// dependency's (work redone after a return).
			if inputs, ok := ready(&b, step, t); ok && !overBudget {
				reason := "initial"
				if t != nil {
					reason = "return"
				}
				actions = append(actions, create(&b, step.ID, reason, "", inputs))
			}
		case t.State == "returned" && step.ReturnsTo == "":
			return pause("blocked", t.ID) // nowhere to send it back: the person answers or stops
		case t.State == "returned":
			target := b.Latest(step.ReturnsTo)
			// Each "one more" the person allows raises both the step's and the flow's limit by one.
			more := b.Count("returns_limit", "more", "")
			if returnsUsed(&b, step.ID) >= step.MaxReturns+moreFor(&b, step.ID) || totalReturns(&b) >= b.Limits.Returns+more {
				return pause("returns_limit", t.ID)
			}
			targetStep, _ := b.Flow.Step(step.ReturnsTo)
			inputs, _ := ready(&b, targetStep, nil)
			inputs = append(inputs, describe("Returned by "+step.ID, t)...)
			if !overBudget {
				actions = append(actions, create(&b, target.Step, "return", t.ID, inputs))
			}
		case t.State == "failed":
			if previous := b.Previous(t); previous != nil && previous.State == "failed" {
				return pause("failed_twice", t.ID)
			}
			if !overBudget {
				actions = append(actions, create(&b, step.ID, "retry", "", t.Inputs))
			}
		case t.State == "blocked":
			return pause("blocked", t.ID)
		case t.State == "interrupted" || t.State == "cancelled" && t.StateReason == "budget":
			if overBudget {
				continue
			}
			if options.Write[step.ID] && !options.RetryInterrupted && !b.Decided("interrupted_write", "retry", t.ID) {
				return pause("interrupted_write", t.ID)
			}
			actions = append(actions, create(&b, step.ID, "retry", "", t.Inputs))
		case t.State == "ready" || t.State == "awaiting_approval":
			if step.Approval == "user" && !approved(&b, step.ID, t.ID) {
				if t.State == "ready" {
					actions = append(actions, Action{Kind: "state", TaskID: t.ID, To: "awaiting_approval"})
				}
				return pause("approval", t.ID)
			}
			if overBudget || options.Write[step.ID] && writing {
				continue
			}
			writing = writing || options.Write[step.ID]
			actions = append(actions, Action{Kind: "start", TaskID: t.ID})
		}
	}
	if overBudget && len(running) == 0 {
		return pause("budget", "")
	}
	if len(actions) == 0 && len(running) == 0 && settled(&b) {
		return []Action{{Kind: "finish", Reason: "completed", Final: final(b)}}
	}
	return actions
}

func create(b *board.Board, step, reason, from string, inputs []string) Action {
	attempt := 1
	if t := b.Latest(step); t != nil {
		attempt = t.Attempt + 1
	}
	return Action{Kind: "create", Step: step, TaskID: board.TaskID(step, attempt), Reason: reason, From: from, Inputs: inputs}
}

// ready says whether every dependency of step has completed after t was created, and returns their results as inputs.
func ready(b *board.Board, step flows.Step, t *board.Task) ([]string, bool) {
	newer := t == nil
	inputs := []string{}
	for _, id := range step.DependsOn {
		dependency := b.Latest(id)
		if dependency == nil || dependency.State != "completed" {
			return nil, false
		}
		if t != nil && dependency.Order > t.Order {
			newer = true
		}
		inputs = append(inputs, describe("Result of "+id, dependency)...)
	}
	return inputs, newer
}

// describe turns a delivery into inputs for the next task: its summary, then its artifacts.
func describe(label string, t *board.Task) []string {
	if t.Delivery == nil {
		return nil
	}
	out := []string{label + ": " + t.Delivery.Summary}
	for _, artifact := range t.Delivery.Artifacts {
		out = append(out, label+" artifact: "+artifact)
	}
	for _, item := range t.Delivery.OpenItems {
		out = append(out, label+" open item: "+item)
	}
	return out
}

// returnHandled says whether the return of t was already acted on: its target has a newer attempt.
func returnHandled(b *board.Board, step flows.Step, t *board.Task) bool {
	target := b.Latest(step.ReturnsTo)
	return target != nil && target.Order > t.Order
}

// returnsUsed counts the returns a step made; totalReturns counts every return of the flow.
func returnsUsed(b *board.Board, step string) int {
	n := 0
	for _, task := range b.Tasks {
		if task.Reason == "return" && task.From != "" && b.Task(task.From) != nil && b.Task(task.From).Step == step {
			n++
		}
	}
	return n
}

func moreFor(b *board.Board, step string) int {
	n := 0
	for _, decision := range b.Decisions {
		if decision.Reason == "returns_limit" && decision.Choice == "more" && b.Task(decision.TaskID) != nil && b.Task(decision.TaskID).Step == step {
			n++
		}
	}
	return n
}

func totalReturns(b *board.Board) int {
	n := 0
	for _, task := range b.Tasks {
		if task.Reason == "return" && task.From != "" {
			n++
		}
	}
	return n
}

func approved(b *board.Board, step, taskID string) bool {
	for _, id := range b.Approved {
		if id == step {
			return true
		}
	}
	// Approving a step covers its later attempts too, after an answer, a retry or a return.
	for _, decision := range b.Decisions {
		if task := b.Task(decision.TaskID); task != nil && task.Step == step && decision.Reason == "approval" && decision.Choice == "approve" {
			return true
		}
	}
	return false
}

func stopping(b board.Board) bool {
	for _, decision := range b.Decisions {
		if decision.Choice == "stop" || decision.Choice == "refuse" {
			return true
		}
	}
	return false
}

// settled says whether every step has finished: completed, skipped, or cut off by a skipped dependency.
func settled(b *board.Board) bool {
	for _, step := range b.Flow.Steps {
		if !done(b, step) {
			return false
		}
	}
	return true
}

func done(b *board.Board, step flows.Step) bool {
	t := b.Latest(step.ID)
	if t != nil {
		return t.State == "completed" || t.State == "cancelled" && t.StateReason == "skipped"
	}
	for _, id := range step.DependsOn {
		dependency, _ := b.Flow.Step(id)
		if skipped(b, dependency) {
			return true
		}
	}
	return false
}

// skipped says whether a step will never complete because it, or a step it depends on, was skipped.
func skipped(b *board.Board, step flows.Step) bool {
	if t := b.Latest(step.ID); t != nil {
		return t.State == "cancelled" && t.StateReason == "skipped"
	}
	for _, id := range step.DependsOn {
		dependency, _ := b.Flow.Step(id)
		if skipped(b, dependency) {
			return true
		}
	}
	return false
}

// final lists the deliveries that make the flow's result (FR-016): the completed steps nothing depends on and, for
// each with returns_to, the work it reviewed.
func final(b board.Board) []string {
	var out []string
	for _, step := range b.Flow.Steps {
		if len(b.Flow.Dependents(step.ID)) > 0 {
			continue
		}
		t := b.Latest(step.ID)
		if t == nil || t.State != "completed" {
			continue
		}
		if step.ReturnsTo != "" {
			if target := b.Latest(step.ReturnsTo); target != nil && target.State == "completed" {
				out = append(out, target.ID)
			}
		}
		out = append(out, t.ID)
	}
	return out
}
