package delegation

import (
	"fmt"
	"strings"
	"testing"
)

func TestRulesCoverTriageWithinLimit(t *testing.T) {
	definitions, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	rules := Rules("example", definitions)
	t.Logf("regras com %d caracteres", len([]rune(rules)))
	if size := len([]rune(rules)); size > maxRules {
		t.Fatalf("regras com %d caracteres", size)
	}
	for id, flow := range definitions.Pipelines {
		if !strings.Contains(rules, "- "+id+": "+flow.Description+"\n") {
			t.Errorf("descrição incompleta de %q", id)
		}
	}
	for _, expected := range []string{
		`"example"`, "- question: ", "- fix: ", "- improvement: ", "- idea: ", "cerne pipeline show",
		"follow-up", "small talk", "without investigating", "explicit command or skill", "not to delegate", "automatic event",
		"explicit choice", "one after another", "ask first", "only if the user asked for the change or accepted your proposal",
		"explicit command or skill skips triage but still uses configured roles",
		"command, skill or specification continuation", "implement or review code",
		"implement and review stages of the improvement flow", "skip triage and define",
		"including a request not to delegate",
	} {
		if !strings.Contains(rules, expected) {
			t.Errorf("regras sem %q", expected)
		}
	}
	for _, expected := range []string{
		"background", "Never switch executors silently", "once at most", "user's confirmation", "Never commit or push", "who executed each stage", "secrets", "specification",
		"Keep conducting the skill", "write in knowledge yourself", "Never delegate tasks that change knowledge or the user's machine",
		"small groups of tasks", "one repository per group", "new demand for each group",
		"omit --demand for its first stage", "pass --demand <id> only within that group",
		"Mark tasks done only after review", "no executor, perform its role yourself",
	} {
		if !strings.Contains(Conduct, expected) {
			t.Errorf("condução sem %q", expected)
		}
	}
}

func TestRulesStayShortWithManyFlowsAndReportInvalidOnes(t *testing.T) {
	definitions := Definitions{Agents: map[string]Agent{"a": {ID: "a"}}, Pipelines: map[string]Pipeline{}}
	for index := range 12 {
		id := fmt.Sprintf("flow-%d", index)
		definitions.Pipelines[id] = Pipeline{ID: id, Description: strings.Repeat("ç", 150), Stages: []Stage{{ID: "s", Agent: "a"}}}
	}
	definitions.Pipelines["broken"] = Pipeline{ID: "broken", Stages: []Stage{{ID: "s", Agent: "missing"}}}
	rules := Rules("w", definitions)
	if size := len([]rune(rules)); size > maxRules {
		t.Fatalf("regras com %d caracteres", size)
	}
	if !strings.Contains(rules, "- broken: invalid definition") || !strings.Contains(rules, "- flow-11") {
		t.Fatal(rules)
	}
}
