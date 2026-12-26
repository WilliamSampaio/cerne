package ceo

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

// AmendTool proposes a change to the running flow (FR-022).
const AmendTool = "amend"

// Change is one change of an amendment (contracts/ceo.md).
type Change struct {
	Op     string      `json:"op"`
	ID     string      `json:"id,omitempty"`
	Step   *flows.Step `json:"step,omitempty"`
	Text   string      `json:"text,omitempty"`
	Tokens *int        `json:"tokens,omitempty"`
}

// Amendment is the input of amend.
type Amendment struct {
	Changes []Change `json:"changes"`
	Reason  string   `json:"reason"`
}

// Amended is the flow after an amendment, ready to be shown and, approved, recorded as flow_amended.
type Amended struct {
	Amendment Amendment
	Flow      flows.Flow
	Goal      string
	Budget    int
	Bindings  map[string]string
	Lines     []string // what changes, one line each, for the person
}

// Amend applies an amendment to the board's flow: only steps not started change, and the result passes the flow
// rules of spec 038 again. set resolves the team of an added step's capability.
func Amend(b board.Board, raw []byte, set teams.Set) (Amended, error) {
	var a Amendment
	if err := decode(raw, &a); err != nil {
		return Amended{}, err
	}
	if err := needText("reason", a.Reason, 1000); err != nil {
		return Amended{}, err
	}
	if len(a.Changes) == 0 || len(a.Changes) > 10 {
		return Amended{}, fmt.Errorf("input-invalid: changes needs 1 to 10 items")
	}
	out := Amended{Amendment: a, Goal: b.Goal, Budget: b.Limits.Budget, Bindings: map[string]string{}}
	for k, v := range b.Bindings {
		out.Bindings[k] = v
	}
	flow := b.Flow
	flow.Steps = append([]flows.Step(nil), b.Flow.Steps...)
	index := func(id string) int {
		for i, step := range flow.Steps {
			if step.ID == id {
				return i
			}
		}
		return -1
	}
	notStarted := func(id string) error {
		if index(id) < 0 {
			return fmt.Errorf("amend-invalid: no step %s in the flow", id)
		}
		if b.Latest(id) != nil {
			return fmt.Errorf("amend-invalid: step %s already started; only steps not started can change", id)
		}
		return nil
	}
	for _, change := range a.Changes {
		switch change.Op {
		case "add_step":
			if change.Step == nil {
				return Amended{}, fmt.Errorf("amend-invalid: add_step needs step")
			}
			step := *change.Step
			if step.ID == "" {
				step.ID = change.ID
			}
			if index(step.ID) >= 0 {
				return Amended{}, fmt.Errorf("amend-invalid: step %s already exists", step.ID)
			}
			if reserved[step.Requires] {
				return Amended{}, fmt.Errorf("flow-capability-reserved: %s is only the CEO's", step.Requires)
			}
			if out.Bindings[step.Requires] == "" {
				candidates := flows.Candidates(set, step.Requires)
				if len(candidates) == 0 {
					return Amended{}, fmt.Errorf("amend-invalid: no team declares %s", step.Requires)
				}
				out.Bindings[step.Requires] = candidates[0]
			}
			flow.Steps = append(flow.Steps, step)
			out.Lines = append(out.Lines, fmt.Sprintf("+ step %s (%s, team %s): %s", step.ID, step.Requires, out.Bindings[step.Requires], step.Deliverable))
		case "remove_step":
			if err := notStarted(change.ID); err != nil {
				return Amended{}, err
			}
			flow.Steps = append(flow.Steps[:index(change.ID)], flow.Steps[index(change.ID)+1:]...)
			out.Lines = append(out.Lines, "- step "+change.ID)
		case "set_deliverable":
			if err := notStarted(change.ID); err != nil {
				return Amended{}, err
			}
			i := index(change.ID)
			out.Lines = append(out.Lines, fmt.Sprintf("~ step %s deliverable: %s → %s", change.ID, flow.Steps[i].Deliverable, change.Text))
			flow.Steps[i].Deliverable = change.Text
		case "set_goal":
			if err := needText("text", change.Text, 2000); err != nil {
				return Amended{}, err
			}
			out.Lines = append(out.Lines, "~ goal: "+change.Text)
			out.Goal = change.Text
		case "set_budget":
			if change.Tokens == nil || *change.Tokens < 0 {
				return Amended{}, fmt.Errorf("amend-invalid: set_budget needs tokens, 0 for none")
			}
			out.Lines = append(out.Lines, fmt.Sprintf("~ budget: %d → %d tokens", out.Budget, *change.Tokens))
			out.Budget = *change.Tokens
		default:
			return Amended{}, fmt.Errorf("amend-invalid: op %q must be add_step, remove_step, set_deliverable, set_goal or set_budget", change.Op)
		}
	}
	data, err := flows.Encode(flow)
	if err != nil {
		return Amended{}, err
	}
	checked, err := flows.Parse(flow.Name, data)
	if err != nil {
		return Amended{}, fmt.Errorf("amend-invalid: the amended flow breaks a flow rule: %v", err)
	}
	checked.Origin, checked.Path = b.Flow.Origin, b.Flow.Path
	checked.Limits.Budget = out.Budget
	out.Flow = checked
	return out, nil
}

// AmendDefinition is the amend tool offered to the CEO during a flow.
var AmendDefinition = conn.Tool{Name: AmendTool, Description: "Propose a change to the running flow for the person to approve: add or remove a step not started, change a not-started step's deliverable, the goal or the budget.", Schema: json.RawMessage(`{"type":"object","properties":{
"changes":{"type":"array","items":{"type":"object","properties":{
"op":{"type":"string","enum":["add_step","remove_step","set_deliverable","set_goal","set_budget"]},
"id":{"type":"string","description":"the step, for remove_step and set_deliverable"},
"step":{"type":"object","description":"add_step: {id, requires, depends_on, deliverable, approval}"},
"text":{"type":"string","description":"the new deliverable or goal"},
"tokens":{"type":"integer","description":"set_budget: the new budget, 0 for none"}},"required":["op"]}},
"reason":{"type":"string"}},"required":["changes","reason"]}`)}

// AmendText is the change as the person sees it before approving.
func AmendText(a Amended) string {
	return "ceo   Amendment: " + a.Amendment.Reason + "\n      " + strings.Join(a.Lines, "\n      ")
}
