package agent

import (
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/skills"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

// TestAlwaysActiveSkillsReachOnlyWriters (spec 046, FR-006, SC-003, SC-004).
func TestAlwaysActiveSkillsReachOnlyWriters(t *testing.T) {
	r, _ := testRuntime(t, DefaultLimits, nil)
	before := map[string]string{}
	for _, access := range []string{"read", "run", "write"} {
		before[access] = mainAgent(r, access).Instructions
	}
	r.Always = []skills.Active{{Skill: skills.Skill{Name: "ponytail", Path: "builtin:ponytail"}, Text: "LAZY"}, {Skill: skills.Skill{Name: "demo", Path: "/x"}, Text: "DEMO"}}
	for _, access := range []string{"read", "run"} { // the assistant role writes; this agent's access is lower
		if got := mainAgent(r, access).Instructions; got != before[access] {
			t.Errorf("%s changed: %q", access, got)
		}
	}
	role, _ := r.Roles.Find("assistant")
	want := role.Instructions + `

Always-active skill: ponytail (level: full; Cerne has no /ponytail command, the person changes the level by asking).
<skill name="ponytail">
LAZY
</skill>

Always-active skill: demo.
<skill name="demo">
DEMO
</skill>` + strings.TrimPrefix(before["write"], role.Instructions)
	if got := mainAgent(r, "write").Instructions; got != want {
		t.Errorf("write: %q", got)
	}
}

func TestAlwaysActiveSkillsReachTeamMembersThatWrite(t *testing.T) {
	got := map[string]bool{}
	r, _ := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		got[role] = strings.Contains(request.Instructions, "LAZY")
		if hasTool(request, DeliverTool) {
			return deliverCall("d", map[string]any{"status": "completed", "summary": "ok", "criteria": []map[string]any{{"criterion": 1, "met": true, "evidence": "seen"}}})
		}
		return done("fine")
	})
	r.Always = []skills.Active{{Skill: skills.Skill{Name: "demo"}, Text: "LAZY"}}
	team := teams.Team{Name: "build", Coordination: "script", Steps: []teams.Step{{Role: "assistant", Instruction: "write"}, {Role: "reviewer", Instruction: "judge"}}}
	if _, err := r.RunTeam(t.Context(), team, teams.Task{Goal: "g", AcceptanceCriteria: []string{"one"}, Inputs: []string{}}, rolemodels.Binding{}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got["assistant"] || got["reviewer"] {
		t.Fatalf("who received it: %v", got)
	}
}
