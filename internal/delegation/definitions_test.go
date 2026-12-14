package delegation

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const validPipeline = `{"version":1,"description":"d","stages":[{"id":"s","agent":"a","access":"read","goal":"g"}],"next":[]}`

func expectFailure(t *testing.T, err error, code, reason, detail string) {
	t.Helper()
	var failure Failure
	if !errors.As(err, &failure) || failure.Code != code || failure.Reason != reason || detail != "" && failure.Detail != detail {
		t.Fatalf("erro = %#v; quero %s/%s/%s", err, code, reason, detail)
	}
}

func TestBuiltinDefinitionsAreValid(t *testing.T) {
	definitions, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(definitions.AgentIDs(), " "); got != "advisor analyst implementer reviewer" {
		t.Fatalf("papéis = %s", got)
	}
	if got := strings.Join(definitions.PipelineIDs(), " "); got != "fix idea improvement question" {
		t.Fatalf("fluxos = %s", got)
	}
	for _, id := range definitions.PipelineIDs() {
		pipeline, err := definitions.Pipeline(id)
		if err != nil {
			t.Errorf("%s: %v", id, err)
		}
		for _, stage := range pipeline.Stages {
			if (stage.Access == Write) != (stage.Agent == "implementer") {
				t.Errorf("%s/%s: acesso %s inesperado", id, stage.ID, stage.Access)
			}
		}
	}
}

func TestBuiltinIdeaUsesReadOnlyAdvisor(t *testing.T) {
	definitions, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	pipeline, err := definitions.Pipeline("idea")
	if err != nil {
		t.Fatal(err)
	}
	if len(pipeline.Stages) != 1 {
		t.Fatalf("passos da ideia = %d; quero 1", len(pipeline.Stages))
	}
	for _, stage := range pipeline.Stages {
		if stage.ID != "assess" || stage.Agent != "advisor" || stage.Access != Read {
			t.Errorf("passo da ideia = %#v; quero assess/advisor/read", stage)
		}
	}
	if got := strings.Join(pipeline.Next, " "); got != "improvement" {
		t.Errorf("próximo fluxo da ideia = %q; quero improvement", got)
	}
}

func TestBuiltinAdvisorRecommendations(t *testing.T) {
	definitions, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	advisor, err := definitions.Agent("advisor")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(advisor.Instructions, "exactly one recommendation") {
		t.Error("papel advisor não exige uma única recomendação")
	}
	var identifiers []string
	for _, line := range strings.Split(advisor.Instructions, "\n") {
		if rest, ok := strings.CutPrefix(line, "- `"); ok {
			if id, _, ok := strings.Cut(rest, "`:"); ok {
				identifiers = append(identifiers, id)
			}
		}
	}
	if got := strings.Join(identifiers, " "); got != "explore reshape park drop specify" {
		t.Errorf("recomendações do advisor = %q", got)
	}
}

func TestParseAgent(t *testing.T) {
	agent, err := ParseAgent("qa", "qa.md", []byte("---\r\ndescription: 'Checks: results'\r\n---\r\n\r\nDo it.\r\n"))
	if err != nil || agent.Description != "Checks: results" || agent.Instructions != "Do it." {
		t.Fatalf("papel = %#v, %v", agent, err)
	}
	for name, test := range map[string]struct{ content, code, reason, detail string }{
		"sem frontmatter":     {"Do it.", "definition-invalid", "syntax", ""},
		"sem fechamento":      {"---\ndescription: d\nDo it.", "definition-invalid", "syntax", ""},
		"sem descrição":       {"---\n\n---\nDo it.", "definition-invalid", "missing-field", "description"},
		"descrição em branco": {"---\ndescription:   \n---\nDo it.", "definition-invalid", "missing-field", "description"},
		"sem corpo":           {"---\ndescription: d\n---\n", "definition-invalid", "missing-field", "instructions"},
		"chave desconhecida":  {"---\ndescription: d\ncolor: red\n---\nx", "definition-invalid", "unknown-field", "color"},
		"chave repetida":      {"---\ndescription: d\ndescription: e\n---\nx", "definition-invalid", "syntax", ""},
		"chave aninhada":      {"---\ndescription: d\n  more: e\n---\nx", "definition-invalid", "syntax", ""},
		"yaml composto":       {"---\ndescription: |\n---\nx", "definition-invalid", "invalid-value", "description"},
		"output":              {"---\ndescription: d\noutput: a.json\n---\nx", "definition-invalid", "unsupported-field", "output"},
		"modelo":              {"---\ndescription: d\nModel: x\n---\nx", "definition-not-neutral", "", "Model"},
		"ferramentas":         {"---\ntools: x\n---\nx", "definition-not-neutral", "", "tools"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseAgent("qa", "qa.md", []byte(test.content))
			expectFailure(t, err, test.code, test.reason, test.detail)
		})
	}
	for _, id := range []string{"", "QA", "a b", "../a", "-a", strings.Repeat("a", 65)} {
		_, err := ParseAgent(id, "file", []byte("---\ndescription: d\n---\nx"))
		expectFailure(t, err, "definition-invalid", "invalid-value", "id")
	}
}

func TestParsePipeline(t *testing.T) {
	if _, err := ParsePipeline("p", "p.json", []byte(validPipeline)); err != nil {
		t.Fatal(err)
	}
	stage := `{"id":"s","agent":"a","access":"read","goal":"g"}`
	replace := func(old, new string) string { return strings.Replace(validPipeline, old, new, 1) }
	for name, test := range map[string]struct{ content, code, reason, detail string }{
		"json inválido":      {"{", "definition-invalid", "syntax", ""},
		"json extra":         {validPipeline + "{}", "definition-invalid", "syntax", ""},
		"versão":             {replace(`"version":1`, `"version":2`), "definition-invalid", "invalid-value", "version"},
		"sem descrição":      {replace(`"description":"d"`, `"description":" "`), "definition-invalid", "missing-field", "description"},
		"sem passos":         {replace(stage, ""), "definition-invalid", "invalid-value", "stages"},
		"passos demais":      {replace(stage, strings.Repeat(stage+",", 10)+stage), "definition-invalid", "invalid-value", "stages"},
		"passo repetido":     {replace(stage, stage+","+stage), "definition-invalid", "invalid-value", "stages[1].id"},
		"acesso":             {replace(`"read"`, `"admin"`), "definition-invalid", "invalid-value", "stages[0].access"},
		"sem objetivo":       {replace(`"goal":"g"`, `"goal":""`), "definition-invalid", "missing-field", "stages[0].goal"},
		"objetivo em branco": {replace(`"goal":"g"`, `"goal":"  "`), "definition-invalid", "missing-field", "stages[0].goal"},
		"chave desconhecida": {replace(`"goal":"g"`, `"goal":"g","color":"x"`), "definition-invalid", "syntax", ""},
		"runtime no passo":   {replace(`"goal":"g"`, `"goal":"g","runtime":"x"`), "definition-not-neutral", "", "runtime"},
		"comando no topo":    {replace(`"version":1`, `"version":1,"command":["x"]`), "definition-not-neutral", "", "command"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParsePipeline("p", "p.json", []byte(test.content))
			expectFailure(t, err, test.code, test.reason, test.detail)
		})
	}
}

func TestPipelineReferencesMustExist(t *testing.T) {
	pipeline, err := ParsePipeline("p", "p.json", []byte(strings.Replace(validPipeline, `"next":[]`, `"next":["q"]`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	definitions := Definitions{Agents: map[string]Agent{}, Pipelines: map[string]Pipeline{"p": pipeline}}
	_, err = definitions.Pipeline("p")
	expectFailure(t, err, "definition-invalid", "unknown-agent", "a")
	definitions.Agents["a"] = Agent{ID: "a"}
	_, err = definitions.Pipeline("p")
	expectFailure(t, err, "definition-invalid", "unknown-pipeline", "q")
	_, err = definitions.Pipeline("missing")
	expectFailure(t, err, "pipeline-not-found", "", "missing")
}

func TestVisibleTextRejectsControls(t *testing.T) {
	for _, value := range []string{"\t", "\u001b", "\u007f", "\u0085"} {
		_, err := ParseAgent("a", "a.md", []byte("---\ndescription: before"+value+"after\n---\nbody"))
		expectFailure(t, err, "definition-invalid", "invalid-value", "description")
		for _, field := range []string{"description", "goal"} {
			encoded, _ := json.Marshal("before" + value + "after")
			content := strings.Replace(validPipeline, `"`+field+`":"`+map[string]string{"description": "d", "goal": "g"}[field]+`"`, `"`+field+`":`+string(encoded), 1)
			_, err := ParsePipeline("p", "p.json", []byte(content))
			if field == "description" {
				expectFailure(t, err, "definition-invalid", "invalid-value", field)
			} else {
				expectFailure(t, err, "definition-invalid", "invalid-value", "stages[0].goal")
			}
		}
	}
	for _, field := range []string{"description", "goal"} {
		encoded, _ := json.Marshal("before\nafter")
		content := strings.Replace(validPipeline, `"`+field+`":"`+map[string]string{"description": "d", "goal": "g"}[field]+`"`, `"`+field+`":`+string(encoded), 1)
		_, err := ParsePipeline("p", "p.json", []byte(content))
		if field == "description" {
			expectFailure(t, err, "definition-invalid", "invalid-value", field)
		} else {
			expectFailure(t, err, "definition-invalid", "invalid-value", "stages[0].goal")
		}
	}
}

func TestParseAgentBodyControls(t *testing.T) {
	for _, body := range []string{"a\u001b[31mb", "a\u0085b", "a\rb", "a\u0085", "\u001b"} {
		_, err := ParseAgent("a", "a.md", []byte("---\ndescription: d\n---\n"+body))
		expectFailure(t, err, "definition-invalid", "invalid-value", "instructions")
	}
	agent, err := ParseAgent("a", "a.md", []byte("---\r\ndescription: d\r\n---\r\nOne:\r\n\ttwo\n\nthree\r\n"))
	if err != nil || agent.Instructions != "One:\n\ttwo\n\nthree" {
		t.Fatalf("papel = %#v, %v", agent, err)
	}
}
