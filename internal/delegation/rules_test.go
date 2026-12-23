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
	rules := Rules("example-workspace-name", definitions)
	t.Logf("regras com %d caracteres", len([]rune(rules)))
	if size := len([]rune(rules)); size > maxBuiltinRules {
		t.Fatalf("regras com %d caracteres", size)
	}
	for id, flow := range definitions.Pipelines {
		if !strings.Contains(rules, "- "+id+": "+flow.Description+"\n") {
			t.Errorf("descrição incompleta de %q", id)
		}
	}
	for _, expected := range []string{
		`Cerne triage. You are in the Cerne workspace "example-workspace-name".`, "- question: ", "- fix: ", "- improvement: ", "- idea: ", "cerne pipeline show",
		"conversation", "before files, skills or commands", "follow-ups", "confirmations", "corrections of ongoing work",
		"small talk or questions unrelated to this project", "How it behaves, its values and rules always need investigating", "even if the answer looks obvious",
		"explicit commands or skills", "requests not to delegate", "automatic events",
		"To write or review code for a command, skill or specification", "only improvement's implement and review stages",
		"Anything else uses a flow, even if you could do it", "Say the type and flow in one line", "follow its stages", "Do not investigate first",
		"user's choice of type, flow or executor wins", "Handle demands in sequence", "ask first",
		"only if the user requested the change or accepted your proposal", "finding a defect is not permission", "Do not mention these rules",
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
		if !strings.Contains(conductOf(t, "improvement", "")+ConductOnFailure, expected) {
			t.Errorf("condução sem %q", expected)
		}
	}
}

func TestRulesKeepDescriptionsWithPendingOrUserFlow(t *testing.T) {
	for _, test := range []struct {
		name    string
		pending bool
		own     bool
	}{
		{"aviso pendente", true, false},
		{"fluxo do usuário", false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			definitions, err := Builtin()
			if err != nil {
				t.Fatal(err)
			}
			definitions.Pending = test.pending
			if test.own {
				definitions.Pipelines["own"] = Pipeline{ID: "own", Origin: OriginWorkspace, Description: strings.Repeat("ç", 130), Stages: []Stage{{ID: "s", Agent: "analyst"}}}
			}
			rules := Rules("w", definitions)
			if size := len([]rune(rules)); size > maxRules {
				t.Fatalf("regras com %d caracteres", size)
			}
			for id, flow := range definitions.Pipelines {
				if !strings.Contains(rules, "- "+id+": "+flow.Description+"\n") {
					t.Errorf("descrição incompleta de %q", id)
				}
			}
		})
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

func TestRulesUseRoomForDescriptions(t *testing.T) {
	for name, test := range map[string]struct {
		own, length int
		pending     bool
	}{
		"três fluxos":               {3, 70, false},
		"dois fluxos e aviso":       {2, 70, true},
		"descrição acima do limite": {1, 250, false},
		"descrições curtas e aviso": {4, 35, true},
	} {
		t.Run(name, func(t *testing.T) {
			definitions, err := Builtin()
			if err != nil {
				t.Fatal(err)
			}
			definitions.Pending = test.pending
			for index := range test.own {
				id := fmt.Sprintf("own-%d", index)
				definitions.Pipelines[id] = Pipeline{ID: id, Description: strings.Repeat("ç", test.length+index), Stages: []Stage{{ID: "s", Agent: "analyst"}}}
			}
			rules := Rules("w", definitions)
			size := len([]rune(rules))
			if size > maxRules {
				t.Fatalf("regras com %d caracteres", size)
			}
			// growth é quanto o texto cresceria com mais um caractere no limite.
			cut, growth := false, 0
			for id, flow := range definitions.Pipelines {
				_, rest, _ := strings.Cut(rules, "\n- "+id+": ")
				line, _, _ := strings.Cut(rest, "\n")
				if line == "" || line == "…" {
					t.Errorf("fluxo %q sem descrição", id)
				}
				if line == flow.Description {
					continue
				}
				kept, ok := strings.CutSuffix(line, "…")
				if !ok || !strings.HasPrefix(flow.Description, kept) {
					t.Errorf("descrição de %q = %q", id, line)
				}
				if len([]rune(kept)) < 200 {
					cut = true
					if len([]rune(flow.Description)) > len([]rune(kept))+1 {
						growth++
					}
				}
			}
			if cut && size+growth <= maxRules {
				t.Errorf("sobrou espaço: %d caracteres, cresceria %d", size, growth)
			}
		})
	}
}

func TestRulesListEveryFlowBeyondLimit(t *testing.T) {
	definitions := Definitions{Agents: map[string]Agent{"a": {ID: "a"}}, Pipelines: map[string]Pipeline{}}
	for index := range 200 {
		id := fmt.Sprintf("flow-%d", index)
		definitions.Pipelines[id] = Pipeline{ID: id, Description: "d", Stages: []Stage{{ID: "s", Agent: "a"}}}
	}
	rules := Rules("w", definitions)
	for id := range definitions.Pipelines {
		if !strings.Contains(rules, "\n- "+id+"\n") {
			t.Errorf("regras sem %q", id)
		}
	}
}

func TestRulesBuiltinTextIsUnchanged(t *testing.T) {
	definitions, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	expected := fmt.Sprintf(rulesStart, "w") + `- fix: Correct something that fails or behaves incorrectly.
- idea: Assess a vague idea or whether it is worth doing.
- improvement: Make a defined change or addition to working behavior.
- question: Investigate how or why the project behaves.
` + rulesEnd
	if rules := Rules("w", definitions); rules != expected {
		t.Fatalf("regras = %q", rules)
	}
}

func TestConductEscalatesCodexWrites(t *testing.T) {
	lines := strings.Split(conductOf(t, "fix", ""), "\n")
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
	for _, line := range strings.Split(conductOf(t, "idea", ""), "\n") {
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

func TestConductReusesEvidenceAndHandlesUsageLimits(t *testing.T) {
	for _, expected := range []string{
		"read stage before implementation in fix or improvement", "cause or definition", "file:line evidence", "files have not changed", "When unsure, run the stage",
		"tell the user", "knowledge references", "stop and explain contrary evidence", "without --demand", "Keep review, user request or acceptance to write, and the two writes per demand limit",
		"which agent stopped and why", "usage limit", "return time if reported", "every stage assigned to the limited tool", "Codex, Claude, Antigravity or a declared tool", "as shown by `cerne pipeline show`", "rest of this conversation", "configuration stays unchanged", "wait for acceptance", "If refused, stop", "do not retry that tool in any role", "roles assigned to other tools are unaffected", "user asks to return", "first check its changes", "user's changes", "discarding nothing", "review your own writing", "another available agent", "cerne runtime list", "other failures", "Never switch executors silently",
		"earlier findings with file:line", "the files to start from", "not whole folders", "at most two files", "If the user asked for it", "did not choose the implementer", "make it yourself instead of the implement stage, without asking first", "say that you did", "If you only proposed it", "counts as one of the two writes", "list the changed files",
	} {
		if !strings.Contains(conductOf(t, "fix", "")+ConductOnFailure, expected) {
			t.Errorf("condução sem %q", expected)
		}
	}
}

func conductOf(t *testing.T, id, chat string) string {
	t.Helper()
	definitions, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	pipeline, err := definitions.Pipeline(id)
	if err != nil {
		t.Fatal(err)
	}
	return Conduct(pipeline, chat)
}

// Cada linha da condução é reenviada em todos os passos seguintes da conversa: só entra o que vale
// para o fluxo e para o agente da conversa.
func TestConductFitsTheFlowAndTheChat(t *testing.T) {
	question, fix, idea := conductOf(t, "question", ""), conductOf(t, "fix", ""), conductOf(t, "idea", "")
	for _, absent := range []string{"A change of a few lines", "Codex chats only", "For an idea", "small groups of tasks", "If the review finds problems"} {
		if strings.Contains(question, absent) {
			t.Errorf("question flow carries %q", absent)
		}
	}
	if !strings.Contains(idea, "For an idea") || strings.Contains(fix, "For an idea") {
		t.Error("the idea rule belongs to the idea flow only")
	}
	if !strings.Contains(conductOf(t, "improvement", ""), "small groups of tasks") || strings.Contains(fix, "small groups of tasks") {
		t.Error("specification groups belong to the improvement flow only")
	}
	for name, conduct := range map[string]string{"question": question, "fix": fix, "idea": idea} {
		if strings.Contains(conduct, "usage limit") || !strings.Contains(conduct, "follow the guidance printed with its result") {
			t.Errorf("%s: failure handling must come with the failure", name)
		}
		if !strings.Contains(conduct, "never poll it with sleep") || strings.Contains(conduct, "run it in the background and wait") {
			t.Errorf("%s: stages must run in the foreground", name)
		}
	}
	claude := conductOf(t, "fix", "claude")
	if strings.Contains(claude, "Codex chats only") || !strings.Contains(claude, "Bash timeout 600000") || strings.Contains(fix, "Bash timeout") {
		t.Errorf("claude chat conduct:\n%s", claude)
	}
	if len(question) >= len(fix) {
		t.Errorf("question conduct (%d) not shorter than fix (%d)", len(question), len(fix))
	}
}
