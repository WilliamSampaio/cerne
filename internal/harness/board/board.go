// Package board projects a flow's task board from the session log (spec 038, FR-008): the log is the only store.
package board

import (
	"encoding/json"
	"fmt"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

// Task is one attempt at a step.
type Task struct {
	ID          string          `json:"task_id"`
	Step        string          `json:"step"`
	Attempt     int             `json:"attempt"`
	Team        string          `json:"team"`
	Inputs      []string        `json:"inputs"`
	Reason      string          `json:"reason"`         // why it was created: initial, return, retry, answer
	From        string          `json:"from,omitempty"` // the task that sent the work back, for a return
	State       string          `json:"state"`
	StateReason string          `json:"state_reason,omitempty"`
	Delivery    *teams.Delivery `json:"delivery,omitempty"`
	Tokens      int             `json:"tokens"`
	Order       int             `json:"-"` // creation order, to tell which task came after which
}

// Pause is why the flow waits for the person.
type Pause struct {
	Reason string `json:"reason"`
	TaskID string `json:"task_id,omitempty"`
}

// Decision is the person's answer to a pause.
type Decision struct {
	Reason string `json:"reason"`
	Choice string `json:"choice"`
	Source string `json:"source"`
	TaskID string `json:"task_id,omitempty"`
	Value  string `json:"value,omitempty"` // the new budget, or the answer to a blocked task
	// DecisionID is the CEO's decision_recorded behind it, when Source is ceo (spec 039).
	DecisionID string `json:"decision_id,omitempty"`
}

// Board is the flow's state as the log tells it.
type Board struct {
	Started   bool
	Flow      flows.Flow
	Goal      string
	Bindings  map[string]string
	Limits    flows.Limits
	Approved  []string
	Tasks     []Task
	Pause     *Pause
	Decisions []Decision
	Warned    bool
	Finished  string
	Used      int      // tokens of every model response since the flow started
	Final     []string // task ids whose deliveries are the flow's result
	Input     int      // the input part of Used
	Output    int      // the output part of Used
}

// TaskID names attempt n of a step.
func TaskID(step string, attempt int) string { return fmt.Sprintf("%s.%d", step, attempt) }

// Latest returns the most recent task of a step, or nil.
func (b *Board) Latest(step string) *Task {
	for i := len(b.Tasks) - 1; i >= 0; i-- {
		if b.Tasks[i].Step == step {
			return &b.Tasks[i]
		}
	}
	return nil
}

// Previous returns the attempt of t's step created just before t, or nil.
func (b *Board) Previous(t *Task) *Task {
	for i := t.Order - 1; i >= 0; i-- {
		if b.Tasks[i].Step == t.Step {
			return &b.Tasks[i]
		}
	}
	return nil
}

// Task returns the task with this id, or nil.
func (b *Board) Task(id string) *Task {
	for i := range b.Tasks {
		if b.Tasks[i].ID == id {
			return &b.Tasks[i]
		}
	}
	return nil
}

// Running lists the tasks that are running.
func (b *Board) Running() []*Task {
	var out []*Task
	for i := range b.Tasks {
		if b.Tasks[i].State == "running" {
			out = append(out, &b.Tasks[i])
		}
	}
	return out
}

// Project reads the board from the session's events. Tokens of a task are the model responses of its agents: the
// subagents whose call_id is the task id, and their own subagents.
func Project(events []session.Event) Board {
	var b Board
	taskOf := map[string]string{} // agent → task id
	for _, event := range events {
		var data map[string]json.RawMessage
		_ = json.Unmarshal(event.Data, &data)
		text := func(key string) string {
			var value string
			_ = json.Unmarshal(data[key], &value)
			return value
		}
		switch event.Type {
		case "flow_started":
			b.Started = true
			_ = json.Unmarshal(data["definition"], &b.Flow)
			_ = json.Unmarshal(data["bindings"], &b.Bindings)
			_ = json.Unmarshal(data["limits"], &b.Limits)
			_ = json.Unmarshal(data["approved_steps"], &b.Approved)
			b.Goal = text("goal")
		case "flow_amended": // spec 039: the new definition holds for the steps not started yet
			_ = json.Unmarshal(data["definition"], &b.Flow)
			if _, ok := data["bindings"]; ok {
				_ = json.Unmarshal(data["bindings"], &b.Bindings)
			}
			if _, ok := data["goal"]; ok {
				b.Goal = text("goal")
			}
			if _, ok := data["budget"]; ok {
				_ = json.Unmarshal(data["budget"], &b.Limits.Budget)
			}
		case "task_created":
			task := Task{ID: text("task_id"), Step: text("step"), Team: text("team"), Reason: text("reason"), From: text("from"), State: "ready", Order: len(b.Tasks)}
			_ = json.Unmarshal(data["attempt"], &task.Attempt)
			_ = json.Unmarshal(data["inputs"], &task.Inputs)
			b.Tasks = append(b.Tasks, task)
		case "task_state":
			if task := b.Task(text("task_id")); task != nil {
				task.State, task.StateReason = text("to"), text("reason")
			}
		case "task_delivered":
			if task := b.Task(text("task_id")); task != nil {
				task.Delivery = &teams.Delivery{}
				_ = json.Unmarshal(data["delivery"], task.Delivery)
			}
		case "flow_paused":
			b.Pause = &Pause{Reason: text("reason"), TaskID: text("task_id")}
		case "flow_decision":
			decision := Decision{Reason: text("reason"), Choice: text("choice"), Source: text("source"), TaskID: text("task_id"), Value: text("value"), DecisionID: text("decision_id")}
			b.Decisions = append(b.Decisions, decision)
			b.Pause = nil
			if decision.Reason == "budget" && decision.Choice == "increase" {
				_, _ = fmt.Sscan(decision.Value, &b.Limits.Budget)
			}
		case "budget_warning":
			b.Warned = true
		case "flow_finished":
			b.Finished = text("status")
			var final []struct {
				TaskID string `json:"task_id"`
			}
			_ = json.Unmarshal(data["final"], &final)
			for _, task := range final {
				b.Final = append(b.Final, task.TaskID)
			}
		case "subagent_started":
			if b.Task(text("call_id")) != nil {
				taskOf[event.Agent] = text("call_id")
			} else if task, ok := taskOf[text("parent")]; ok {
				taskOf[event.Agent] = task
			}
		case "model_response":
			if !b.Started {
				continue
			}
			var usage struct {
				In  int `json:"input_tokens"`
				Out int `json:"output_tokens"`
			}
			_ = json.Unmarshal(data["usage"], &usage)
			b.Used += usage.In + usage.Out
			b.Input += usage.In
			b.Output += usage.Out
			if task := b.Task(taskOf[event.Agent]); task != nil {
				task.Tokens += usage.In + usage.Out
			}
		}
	}
	return b
}

// Decided says whether the person made this choice for this task.
func (b *Board) Decided(reason, choice, taskID string) bool {
	for _, decision := range b.Decisions {
		if decision.Reason == reason && decision.Choice == choice && decision.TaskID == taskID {
			return true
		}
	}
	return false
}

// Count returns how many decisions match.
func (b *Board) Count(reason, choice, taskID string) int {
	n := 0
	for _, decision := range b.Decisions {
		if decision.Reason == reason && decision.Choice == choice && (taskID == "" || decision.TaskID == taskID) {
			n++
		}
	}
	return n
}
