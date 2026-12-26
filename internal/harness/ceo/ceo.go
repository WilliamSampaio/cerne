// Package ceo holds what the CEO agent proposes and how code checks it (spec 039): the CEO reads and proposes,
// the person approves, and the harness runs.
package ceo

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

const ProposeTool = "propose"

// Proposal is the input of propose (contracts/ceo.md).
type Proposal struct {
	Mode      string            `json:"mode"`
	Goal      string            `json:"goal"`
	Criteria  []string          `json:"criteria"`
	Reason    string            `json:"reason"`
	Team      string            `json:"team,omitempty"`
	Flow      *FlowChoice       `json:"flow,omitempty"`
	Bindings  map[string]string `json:"bindings,omitempty"`
	Budget    int               `json:"budget,omitempty"`
	Decisions []string          `json:"decisions,omitempty"`
}

// FlowChoice names a catalog flow or carries a composed YAML definition.
type FlowChoice struct {
	Name       string `json:"name,omitempty"`
	Definition string `json:"definition,omitempty"`
}

// Catalog is what the CEO may choose from.
type Catalog struct {
	Teams    teams.Set
	Flows    flows.Set
	Bindings map[string]string // saved capability → team
	Budget   int               // --budget; 0 means none
}

// reserved capabilities only the CEO itself uses.
var reserved = map[string]bool{"council": true}

// Validate checks a proposal and gives the flow it runs, for mode flow. An error goes back to the CEO as the tool's error.
func Validate(raw []byte, c Catalog) (Proposal, flows.Flow, error) {
	var p Proposal
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&p); err != nil {
		return p, flows.Flow{}, fmt.Errorf("proposal-invalid: %v", err)
	}
	fail := func(format string, values ...any) (Proposal, flows.Flow, error) {
		return p, flows.Flow{}, fmt.Errorf("proposal-invalid: "+format, values...)
	}
	switch {
	case strings.TrimSpace(p.Goal) == "" || len(p.Goal) > 2000:
		return fail("goal is required, up to 2000 characters")
	case strings.TrimSpace(p.Reason) == "" || len(p.Reason) > 1000:
		return fail("reason is required, up to 1000 characters")
	case len(p.Criteria) < 1 || len(p.Criteria) > 10:
		return fail("criteria needs 1 to 10 items")
	case p.Budget < 0 || c.Budget > 0 && p.Budget > c.Budget:
		return fail("budget %d is above the session's --budget %d", p.Budget, c.Budget)
	}
	for _, criterion := range p.Criteria {
		if strings.TrimSpace(criterion) == "" {
			return fail("criteria cannot be empty")
		}
	}
	switch p.Mode {
	case "team":
		if p.Flow != nil || len(p.Bindings) > 0 {
			return fail("mode team takes team, not flow or bindings")
		}
		team, ok := c.Teams.Find(p.Team)
		if !ok {
			return fail("no team named %q; choose one from the catalog", p.Team)
		}
		if reservedTeam(team) {
			return fail("team %s is the CEO's own; use ask_council", p.Team)
		}
		return p, flows.Flow{}, nil
	case "flow":
		if p.Team != "" || p.Flow == nil {
			return fail("mode flow takes flow, not team")
		}
		flow, err := p.flow(c)
		if err != nil {
			return p, flows.Flow{}, err
		}
		resolution := flows.Resolve(flow, c.Teams, merge(c.Bindings, p.Bindings))
		if len(resolution.Missing) > 0 {
			return fail("no team declares %s", strings.Join(resolution.Missing, ", "))
		}
		for capability, team := range p.Bindings {
			if !contains(flows.Candidates(c.Teams, capability), team) {
				return fail("team %s does not declare %s", team, capability)
			}
		}
		return p, flow, nil
	}
	return fail("mode must be team or flow; answer in plain text otherwise")
}

// Composed tells whether a propose call carries a composed flow definition.
func Composed(raw []byte) bool {
	var p struct {
		Flow FlowChoice `json:"flow"`
	}
	return json.Unmarshal(raw, &p) == nil && p.Flow.Definition != ""
}

// FallBack turns a propose call whose composed flow failed too often into one for the builtin generic flow, with
// the reason (FR-005).
func FallBack(raw []byte, cause error) []byte {
	var p map[string]any
	if json.Unmarshal(raw, &p) != nil {
		return raw
	}
	p["flow"] = map[string]any{"name": "generic"}
	reason, _ := p["reason"].(string)
	p["reason"] = strings.TrimSpace(reason + " (Fell back to the generic flow: the composed flow was invalid three times; last: " + strings.Join(strings.Fields(cause.Error()), " ") + ")")
	out, err := json.Marshal(p)
	if err != nil {
		return raw
	}
	return out
}

func (p Proposal) flow(c Catalog) (flows.Flow, error) {
	choice := p.Flow
	if (choice.Name == "") == (choice.Definition == "") {
		return flows.Flow{}, errors.New("proposal-invalid: flow takes name or definition, one of them")
	}
	var flow flows.Flow
	if choice.Name != "" {
		found, ok := c.Flows.Find(choice.Name)
		if !ok {
			return flows.Flow{}, fmt.Errorf("proposal-invalid: no flow named %q; choose one from the catalog or compose one", choice.Name)
		}
		flow = found
	} else {
		var head struct {
			Name string `yaml:"name"`
		}
		_ = yaml.Unmarshal([]byte(choice.Definition), &head) // Parse reports a bad document
		parsed, err := flows.Parse(head.Name, []byte(choice.Definition))
		if err != nil {
			return flows.Flow{}, fmt.Errorf("proposal-invalid: composed flow: %v", err)
		}
		if _, taken := c.Flows.Find(parsed.Name); taken {
			return flows.Flow{}, fmt.Errorf("proposal-invalid: composed flow: the name %s is taken by a catalog flow; use that one or choose another name", parsed.Name)
		}
		parsed.Origin = "composed"
		flow = parsed
	}
	for _, step := range flow.Steps {
		if reserved[step.Requires] {
			return flows.Flow{}, fmt.Errorf("flow-capability-reserved: step %s requires %s, which only the CEO uses", step.ID, step.Requires)
		}
	}
	return flow, nil
}

// reservedTeam tells a team only the CEO uses, such as the Council.
func reservedTeam(team teams.Team) bool {
	for _, capability := range team.Capabilities {
		if reserved[capability] {
			return true
		}
	}
	return false
}

func merge(saved, extra map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range saved {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// Summary is the catalog the CEO reads: names, descriptions and capabilities, never role bodies (principle V).
func Summary(c Catalog) string {
	var b strings.Builder
	b.WriteString("\n\n## Catalog\n\nTeams (name: capabilities — description):\n")
	for _, team := range c.Teams.Teams {
		if reservedTeam(team) {
			continue
		}
		fmt.Fprintf(&b, "- %s: %s — %s\n", team.Name, strings.Join(team.Capabilities, ", "), team.Description)
	}
	b.WriteString("\nFlows (name version — when to use; steps as id(capability)):\n")
	for _, flow := range c.Flows.Flows {
		steps := make([]string, 0, len(flow.Steps))
		for _, step := range flow.Steps {
			steps = append(steps, step.ID+"("+step.Requires+")")
		}
		fmt.Fprintf(&b, "- %s %s — %s; steps: %s\n", flow.Name, flow.Version, flow.WhenToUse, strings.Join(steps, " → "))
	}
	if len(c.Bindings) > 0 {
		keys := make([]string, 0, len(c.Bindings))
		for k := range c.Bindings {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("\nSaved bindings: ")
		for i, k := range keys {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(k + " → " + c.Bindings[k])
		}
		b.WriteString("\n")
	}
	if c.Budget > 0 {
		fmt.Fprintf(&b, "\nSession budget: %d tokens.\n", c.Budget)
	}
	return b.String()
}

// ProposeDefinition is the propose tool offered to the CEO.
var ProposeDefinition = conn.Tool{Name: ProposeTool, Description: "Propose work for the person to approve: a team for a bounded task, or a flow for work in steps. Ends your turn; the person's decision comes back to you.", Schema: json.RawMessage(`{"type":"object","properties":{
"mode":{"type":"string","enum":["team","flow"]},
"goal":{"type":"string"},
"criteria":{"type":"array","items":{"type":"string"}},
"reason":{"type":"string"},
"team":{"type":"string","description":"mode team: a team from the catalog"},
"flow":{"type":"object","properties":{"name":{"type":"string","description":"a flow from the catalog"},"definition":{"type":"string","description":"a composed flow in YAML, only when no catalog flow fits. Keys: name (new, lowercase-dashes), version, description, when_to_use, steps: a map from step id to {requires: one capability a team declares, deliverable, depends_on: [step ids], approval: user (optional), returns_to: step id (optional)}. Example:\nname: research-review\nversion: 1.0.0\ndescription: Researches, then reviews the findings.\nwhen_to_use: a question to answer from the project\nsteps:\n  research:\n    requires: research\n    deliverable: findings with sources\n  review:\n    requires: review\n    depends_on: [research]\n    deliverable: a verdict on the findings"}}},
"bindings":{"type":"object","additionalProperties":{"type":"string"},"description":"capability → team, only where several teams declare it"},
"budget":{"type":"integer","description":"tokens, optional"},
"decisions":{"type":"array","items":{"type":"string"}}},
"required":["mode","goal","criteria","reason"]}`)}
