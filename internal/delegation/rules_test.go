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

func TestConductEscalatesCodexWrites(t *testing.T) {
	lines := strings.Split(Conduct, "\n")
	for index, line := range lines {
		if !strings.Contains(line, "Run the command exactly as shown") {
			continue
		}
		if index+1 >= len(lines) {
			t.Fatal("condução sem orientação após o comando")
		}
		guidance := lines[index+1]
		for _, expected := range []string{
			"Codex chats only", "cerne delegate write", "outside the sandbox", "first attempt",
			`sandbox_permissions: "require_escalated"`, "audit", "agent network",
			"User approval is still required", "approval cannot be shown", "stop", "codex -a on-request",
		} {
			if !strings.Contains(guidance, expected) {
				t.Errorf("orientação sem %q", expected)
			}
		}
		if strings.Contains(guidance, "cerne delegate read") {
			t.Error("orientação de escrita também menciona leitura")
		}
		return
	}
	t.Fatal("condução sem instrução de execução do comando")
}

func TestConductRequiresFreshAuthorizationForIdeaSpecification(t *testing.T) {
	for _, line := range strings.Split(Conduct, "\n") {
		if !strings.Contains(line, "For an idea") {
			continue
		}
		for _, expected := range []string{
			"one recommendation", "specify", "fresh explicit authorization",
			"before starting a specification", "prior consent", "declined or unanswered",
		} {
			if !strings.Contains(line, expected) {
				t.Errorf("regra da ideia sem %q", expected)
			}
		}
		return
	}
	t.Fatal("condução sem regra para a ideia")
}
