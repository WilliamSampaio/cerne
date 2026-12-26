package ceo

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

// The CEO's tools for deciding (contracts/ceo.md).
const (
	AskResearchTool = "ask_research"
	AskCouncilTool  = "ask_council"
	DecideTool      = "decide"
)

// MaxResearchRounds is how many times the CEO may ask Research before it records a decision.
const MaxResearchRounds = 2

// ResearchRequest is the input of ask_research.
type ResearchRequest struct {
	Question   string `json:"question"`
	Hypothesis string `json:"hypothesis,omitempty"`
}

// CouncilRequest is the input of ask_council.
type CouncilRequest struct {
	Question string   `json:"question"`
	Dossier  string   `json:"dossier,omitempty"`
	Options  []string `json:"options,omitempty"`
}

// Decision is the input of decide.
type Decision struct {
	Question    string   `json:"question"`
	Dossier     string   `json:"dossier,omitempty"`
	Opinions    []string `json:"opinions,omitempty"`
	Choice      string   `json:"choice"`
	Reason      string   `json:"reason"`
	Divergences []string `json:"divergences,omitempty"`
	TaskID      *string  `json:"task_id,omitempty"`
	Input       *string  `json:"input,omitempty"`
}

func decode(raw []byte, into any) error {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("input-invalid: %v", err)
	}
	return nil
}

func needText(name, value string, most int) error {
	if strings.TrimSpace(value) == "" || len([]rune(value)) > most {
		return fmt.Errorf("input-invalid: %s is required, up to %d characters", name, most)
	}
	return nil
}

// ParseResearch checks an ask_research call.
func ParseResearch(raw []byte) (ResearchRequest, error) {
	var r ResearchRequest
	if err := decode(raw, &r); err != nil {
		return r, err
	}
	if err := needText("question", r.Question, 2000); err != nil {
		return r, err
	}
	if len([]rune(r.Hypothesis)) > 2000 {
		return r, fmt.Errorf("input-invalid: hypothesis is up to 2000 characters")
	}
	return r, nil
}

// ParseCouncil checks an ask_council call; dossierKnown says whether a dossier id exists in this session.
func ParseCouncil(raw []byte, dossierKnown func(string) bool) (CouncilRequest, error) {
	var r CouncilRequest
	if err := decode(raw, &r); err != nil {
		return r, err
	}
	if err := needText("question", r.Question, 2000); err != nil {
		return r, err
	}
	if len(r.Options) > 5 {
		return r, fmt.Errorf("input-invalid: options takes up to 5 items")
	}
	if r.Dossier != "" && !dossierKnown(r.Dossier) {
		return r, fmt.Errorf("input-invalid: no dossier %s in this session", r.Dossier)
	}
	return r, nil
}

// ParseDecision checks a decide call; known says whether a dossier or opinion id exists in this session.
func ParseDecision(raw []byte, known func(string) bool) (Decision, error) {
	var d Decision
	if err := decode(raw, &d); err != nil {
		return d, err
	}
	for _, field := range []struct {
		name, value string
		most        int
	}{{"question", d.Question, 2000}, {"choice", d.Choice, 2000}, {"reason", d.Reason, 2000}} {
		if err := needText(field.name, field.value, field.most); err != nil {
			return d, err
		}
	}
	for _, id := range append([]string{d.Dossier}, d.Opinions...) {
		if id != "" && !known(id) {
			return d, fmt.Errorf("input-invalid: no dossier or opinion %q in this session; cite ids such as dos-1 or op-1-skeptic, or leave dossier and opinions out", id)
		}
	}
	if d.Input != nil && len([]rune(*d.Input)) > 4000 {
		return d, fmt.Errorf("input-invalid: input is up to 4000 characters")
	}
	return d, nil
}

// Tool definitions offered to the CEO next to propose.
var (
	AskResearchDefinition = conn.Tool{Name: AskResearchTool, Description: "Ask Research to find facts with sources about one question, in the project and on the web. Returns a dossier with an id. Up to 2 rounds before you decide.", Schema: json.RawMessage(`{"type":"object","properties":{"question":{"type":"string"},"hypothesis":{"type":"string","description":"optional: what you expect, for Research to confirm or refute"}},"required":["question"]}`)}
	AskCouncilDefinition  = conn.Tool{Name: AskCouncilTool, Description: "Ask the Council (pragmatist, skeptic, user-advocate) for their recommendations on a decision, with a dossier id. Returns one opinion per member, each with an id.", Schema: json.RawMessage(`{"type":"object","properties":{"question":{"type":"string"},"dossier":{"type":"string","description":"a dossier id from ask_research"},"options":{"type":"array","items":{"type":"string"},"description":"up to 5 options to weigh"}},"required":["question"]}`)}
	DecideDefinition      = conn.Tool{Name: DecideTool, Description: "Record a decision with the dossier and opinions behind it and the divergences you weighed. Returns the decision id; cite it in propose's decisions.", Schema: json.RawMessage(`{"type":"object","properties":{"question":{"type":"string"},"dossier":{"type":"string","description":"optional: a dossier id from ask_research, such as dos-1"},"opinions":{"type":"array","items":{"type":"string"},"description":"optional: opinion ids from ask_council, such as op-1-skeptic"},"choice":{"type":"string"},"reason":{"type":"string"},"divergences":{"type":"array","items":{"type":"string"}},"task_id":{"type":"string","description":"only when settling a paused flow task; leave it out otherwise"},"input":{"type":"string","description":"only with choice answer on a blocked flow task: the information it needs"}},"required":["question","choice","reason"]}`)}
)

// ceoChoice is what the CEO may choose alone on each pause (FR-021).
var ceoChoice = map[string]string{"failed_twice": "retry", "blocked": "answer"}

// Allowed tells whether the CEO may settle a flow pause alone (FR-021, contracts/ceo.md "Quem decide"): retry after
// failed_twice and answer a blocked task, each once per step in the whole flow. Anything else goes to the person.
func Allowed(b board.Board, reason, choice, taskID string) bool {
	if b.Pause == nil || b.Pause.Reason != reason || b.Pause.TaskID != taskID || ceoChoice[reason] == "" || ceoChoice[reason] != choice {
		return false
	}
	task := b.Task(taskID)
	if task == nil {
		return false
	}
	for _, earlier := range b.Decisions {
		if done := b.Task(earlier.TaskID); earlier.Source == "ceo" && earlier.Choice == choice && done != nil && done.Step == task.Step {
			return false
		}
	}
	return true
}

// MayDecide tells whether a pause is one the CEO may still settle alone.
func MayDecide(b board.Board) bool {
	return b.Pause != nil && Allowed(b, b.Pause.Reason, ceoChoice[b.Pause.Reason], b.Pause.TaskID)
}
