package dispatch

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

// sim plays the dispatcher loop against Next without running teams: each started task delivers the status that
// outcome gives it.
type sim struct {
	t       *testing.T
	events  []session.Event
	options Options
	started []string // task ids, in start order
}

func newSim(t *testing.T, yaml string, approved []string, write ...string) *sim {
	flow, err := flows.Parse("f", []byte("name: f\nversion: 1.0.0\ndescription: d\nwhen_to_use: w\n"+yaml))
	if err != nil {
		t.Fatal(err)
	}
	s := &sim{t: t, options: Options{Write: map[string]bool{}}}
	for _, step := range write {
		s.options.Write[step] = true
	}
	s.add("flow_started", map[string]any{"definition": flow, "goal": "g", "limits": flow.Limits, "approved_steps": approved})
	return s
}

func (s *sim) add(kind string, data map[string]any) {
	raw, _ := json.Marshal(data)
	s.events = append(s.events, session.Event{Seq: len(s.events) + 1, Type: kind, Agent: "main", Data: raw})
}

func (s *sim) board() board.Board { return board.Project(s.events) }

// step applies Next until it returns nothing, and returns the actions.
func (s *sim) step() []Action {
	var all []Action
	for range 50 {
		actions := Next(s.board(), s.options)
		if len(actions) == 0 {
			return all
		}
		all = append(all, actions...)
		for _, action := range actions {
			b := s.board()
			switch action.Kind {
			case "create":
				attempt := 1
				if t := b.Latest(action.Step); t != nil {
					attempt = t.Attempt + 1
				}
				s.add("task_created", map[string]any{"task_id": action.TaskID, "step": action.Step, "attempt": attempt, "inputs": action.Inputs, "reason": action.Reason, "from": action.From})
			case "state":
				s.add("task_state", map[string]any{"task_id": action.TaskID, "to": action.To, "reason": action.Reason})
			case "start":
				s.add("task_state", map[string]any{"task_id": action.TaskID, "to": "running"})
				s.started = append(s.started, action.TaskID)
			case "pause":
				s.add("flow_paused", map[string]any{"reason": action.Reason, "task_id": action.TaskID})
			case "finish":
				s.add("flow_finished", map[string]any{"status": action.Reason})
			case "warn":
				s.add("budget_warning", map[string]any{})
			}
		}
	}
	s.t.Fatal("Next did not settle")
	return nil
}

func (s *sim) deliver(taskID, status string) {
	s.add("task_delivered", map[string]any{"task_id": taskID, "delivery": teams.Delivery{Status: status, Summary: "done " + taskID, Artifacts: []string{taskID + ".md"}}})
	s.add("task_state", map[string]any{"task_id": taskID, "to": status})
}

func (s *sim) decide(reason, choice, taskID string) {
	s.add("flow_decision", map[string]any{"reason": reason, "choice": choice, "source": "user", "task_id": taskID})
}

// run delivers every running task with outcome until the flow pauses or finishes.
func (s *sim) run(outcome func(taskID string) string) board.Board {
	for range 100 {
		s.step()
		b := s.board()
		running := b.Running()
		if len(running) == 0 {
			return b
		}
		for _, task := range running {
			s.deliver(task.ID, outcome(task.ID))
		}
	}
	s.t.Fatal("flow did not end")
	return board.Board{}
}

func completed(string) string { return "completed" }

const generic = "steps:\n  understand: {requires: research, deliverable: facts}\n  plan: {requires: planning, depends_on: [understand], deliverable: plan}\n  execute: {requires: implementation, depends_on: [plan], approval: user, deliverable: done}\n  verify: {requires: review, depends_on: [execute], returns_to: execute, max_returns: 2, deliverable: ok}\n"

func TestFlowRunsInDependencyOrderAndBuildsTheFinalResult(t *testing.T) {
	s := newSim(t, generic, []string{"execute"}, "execute")
	b := s.run(completed)
	if b.Finished != "completed" || strings.Join(s.started, ",") != "understand.1,plan.1,execute.1,verify.1" {
		t.Fatalf("finished=%q started=%v", b.Finished, s.started)
	}
	execute := b.Latest("execute")
	if !slices.Contains(execute.Inputs, "Result of plan: done plan.1") || !slices.Contains(execute.Inputs, "Result of plan artifact: plan.1.md") {
		t.Fatalf("inputs=%v", execute.Inputs)
	}
	last := Next(s.board(), s.options)
	if last != nil {
		t.Fatalf("actions after finish: %v", last)
	}
}

func TestReadsRunInParallelWritesQueueAndJoinsGetEveryInput(t *testing.T) {
	s := newSim(t, "steps:\n  w1: {requires: x, deliverable: d}\n  w2: {requires: x, deliverable: d}\n  r: {requires: y, deliverable: d}\n  join: {requires: y, depends_on: [w1, w2, r], deliverable: d}\n", nil, "w1", "w2")
	s.step()
	if strings.Join(s.started, ",") != "w1.1,r.1" {
		t.Fatalf("first starts=%v", s.started)
	}
	s.deliver("r.1", "completed")
	s.step()
	if len(s.started) != 2 {
		t.Fatalf("w2 started while w1 runs: %v", s.started)
	}
	s.deliver("w1.1", "completed")
	s.step()
	if s.started[2] != "w2.1" {
		t.Fatalf("starts=%v", s.started)
	}
	b := s.run(completed)
	if inputs := b.Latest("join").Inputs; len(inputs) != 6 || b.Finished != "completed" {
		t.Fatalf("join inputs=%v finished=%q", inputs, b.Finished)
	}
}

func TestReturnsRedoTheWorkThenPauseAtTheLimit(t *testing.T) {
	s := newSim(t, "steps:\n  a: {requires: x, deliverable: d}\n  b: {requires: y, depends_on: [a], deliverable: d}\n  c: {requires: z, depends_on: [b], returns_to: a, max_returns: 1, deliverable: d}\n", nil)
	b := s.run(func(id string) string {
		if strings.HasPrefix(id, "c.") {
			return "returned"
		}
		return "completed"
	})
	if strings.Join(s.started, ",") != "a.1,b.1,c.1,a.2,b.2,c.2" {
		t.Fatalf("started=%v", s.started)
	}
	a2 := b.Task("a.2")
	if a2.Reason != "return" || a2.From != "c.1" || !slices.Contains(a2.Inputs, "Returned by c: done c.1") {
		t.Fatalf("a.2=%+v", a2)
	}
	if b.Pause == nil || b.Pause.Reason != "returns_limit" || b.Pause.TaskID != "c.2" {
		t.Fatalf("pause=%+v", b.Pause)
	}
	s.decide("returns_limit", "more", "c.2")
	s.step()
	if b := s.board(); b.Latest("a").ID != "a.3" {
		t.Fatalf("one more return did not redo a: %v", b.Latest("a"))
	}
	// Accepting the returned delivery as it is finishes the flow.
	s.run(func(id string) string {
		if strings.HasPrefix(id, "c.") {
			return "returned"
		}
		return "completed"
	})
	s.decide("returns_limit", "accept", "c.3")
	s.add("task_state", map[string]any{"task_id": "c.3", "to": "completed", "reason": "accepted"})
	b = s.run(completed)
	if b.Finished != "completed" {
		t.Fatalf("finished=%q pause=%+v", b.Finished, b.Pause)
	}
}

func TestFailuresRetryOnceThenPauseAndSkipCancelsDependents(t *testing.T) {
	s := newSim(t, "steps:\n  a: {requires: x, deliverable: d}\n  b: {requires: y, depends_on: [a], deliverable: d}\n  c: {requires: y, deliverable: d}\n", nil)
	b := s.run(func(id string) string {
		if strings.HasPrefix(id, "a.") {
			return "failed"
		}
		return "completed"
	})
	if b.Pause == nil || b.Pause.Reason != "failed_twice" || b.Pause.TaskID != "a.2" || b.Latest("c").State != "completed" {
		t.Fatalf("pause=%+v", b.Pause)
	}
	s.decide("failed_twice", "skip", "a.2")
	s.add("task_state", map[string]any{"task_id": "a.2", "to": "cancelled", "reason": "skipped"})
	if b = s.run(completed); b.Finished != "completed" || b.Latest("b") != nil {
		t.Fatalf("finished=%q b=%v", b.Finished, b.Latest("b"))
	}
}

func TestBlockedApprovalAndStopPause(t *testing.T) {
	s := newSim(t, "steps:\n  a: {requires: x, deliverable: d}\n  b: {requires: y, depends_on: [a], approval: user, deliverable: d}\n", nil)
	b := s.run(completed)
	if b.Pause == nil || b.Pause.Reason != "approval" || b.Latest("b").State != "awaiting_approval" {
		t.Fatalf("pause=%+v", b.Pause)
	}
	s.decide("approval", "approve", "b.1")
	if b = s.run(func(string) string { return "blocked" }); b.Pause == nil || b.Pause.Reason != "blocked" {
		t.Fatalf("pause=%+v", b.Pause)
	}
	s.decide("blocked", "stop", "b.1")
	if b = s.run(completed); b.Finished != "stopped" {
		t.Fatalf("finished=%q", b.Finished)
	}
}

func TestReturnedWithoutReturnsToPausesAsBlocked(t *testing.T) {
	s := newSim(t, "steps:\n  a: {requires: x, deliverable: d}\n", nil)
	if b := s.run(func(string) string { return "returned" }); b.Pause == nil || b.Pause.Reason != "blocked" || b.Pause.TaskID != "a.1" {
		t.Fatalf("pause=%+v", b.Pause)
	}
	s.decide("blocked", "stop", "a.1")
	if b := s.run(completed); b.Finished != "stopped" {
		t.Fatalf("finished=%q", b.Finished)
	}
}

func TestApprovingAStepCoversItsLaterAttempts(t *testing.T) {
	s := newSim(t, "steps:\n  a: {requires: x, approval: user, deliverable: d}\n", nil)
	s.run(completed)
	s.decide("approval", "approve", "a.1")
	if b := s.run(func(string) string { return "blocked" }); b.Pause == nil || b.Pause.Reason != "blocked" {
		t.Fatalf("pause=%+v", b.Pause)
	}
	s.decide("blocked", "answer", "a.1")
	s.add("task_created", map[string]any{"task_id": "a.2", "step": "a", "attempt": 2, "team": "", "inputs": []string{"Answer from the person: go"}, "reason": "answer"}) // as Runner.decide does
	if b := s.run(completed); b.Finished != "completed" || b.Latest("a").ID != "a.2" {
		t.Fatalf("finished=%q pause=%+v", b.Finished, b.Pause)
	}
}

func TestBudgetWarnsPausesAndRetriesAfterAnIncrease(t *testing.T) {
	s := newSim(t, "limits: {budget: 100}\nsteps:\n  a: {requires: x, deliverable: d}\n  b: {requires: x, depends_on: [a], deliverable: d}\n", nil)
	s.step()
	s.add("model_response", map[string]any{"usage": map[string]int{"input_tokens": 70, "output_tokens": 15}})
	if actions := s.step(); len(actions) != 1 || actions[0].Kind != "warn" {
		t.Fatalf("actions=%v", actions)
	}
	s.add("model_response", map[string]any{"usage": map[string]int{"input_tokens": 20}})
	// The loop cancels the running task when the budget runs out.
	s.add("task_state", map[string]any{"task_id": "a.1", "to": "cancelled", "reason": "budget"})
	s.step()
	if b := s.board(); b.Pause == nil || b.Pause.Reason != "budget" || b.Used != 105 {
		t.Fatalf("pause=%+v used=%d", b.Pause, b.Used)
	}
	s.add("flow_decision", map[string]any{"reason": "budget", "choice": "increase", "value": "1000", "source": "user"})
	s.step()
	if b := s.board(); b.Latest("a").ID != "a.2" || b.Latest("a").State != "running" {
		t.Fatalf("a=%+v", b.Latest("a"))
	}
}

func TestInterruptedWritesNeedConfirmationReadsRunAgain(t *testing.T) {
	s := newSim(t, "steps:\n  w: {requires: x, deliverable: d}\n  r: {requires: y, deliverable: d}\n", nil, "w")
	s.step()
	s.add("task_state", map[string]any{"task_id": "w.1", "to": "interrupted"})
	s.add("task_state", map[string]any{"task_id": "r.1", "to": "interrupted"})
	s.step()
	b := s.board()
	if b.Pause == nil || b.Pause.Reason != "interrupted_write" || b.Latest("r").ID != "r.1" {
		t.Fatalf("pause=%+v", b.Pause)
	}
	s.options.RetryInterrupted = true
	s.decide("interrupted_write", "retry", "w.1")
	if b = s.run(completed); b.Finished != "completed" || b.Latest("w").ID != "w.2" || b.Latest("r").ID != "r.2" {
		t.Fatalf("finished=%q w=%v r=%v", b.Finished, b.Latest("w"), b.Latest("r"))
	}
}

func TestProjectCountsTokensPerTaskThroughSubagents(t *testing.T) {
	s := newSim(t, "steps:\n  a: {requires: x, deliverable: d}\n", nil)
	s.step()
	raw := func(v any) json.RawMessage { data, _ := json.Marshal(v); return data }
	s.events = append(s.events,
		session.Event{Type: "subagent_started", Agent: "a1", Data: raw(map[string]any{"call_id": "a.1", "parent": "main"})},
		session.Event{Type: "subagent_started", Agent: "a2", Data: raw(map[string]any{"call_id": "x", "parent": "a1"})},
		session.Event{Type: "model_response", Agent: "a1", Data: raw(map[string]any{"usage": map[string]int{"input_tokens": 10, "output_tokens": 1}})},
		session.Event{Type: "model_response", Agent: "a2", Data: raw(map[string]any{"usage": map[string]int{"input_tokens": 5}})},
	)
	if b := s.board(); b.Task("a.1").Tokens != 16 || b.Used != 16 {
		t.Fatalf("tokens=%d used=%d", b.Task("a.1").Tokens, b.Used)
	}
}
