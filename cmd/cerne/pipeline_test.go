package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const pendingNotice = "aviso: este workspace tem fluxos ou papéis próprios"

func roleDefinition(description string) string {
	return "---\ndescription: " + description + "\n---\n\nCorpo do papel.\n"
}

// releaseFlow lê com o papel próprio releaser e escreve com um papel inicial.
const releaseFlow = `{"version":1,"description":"Publica uma versão.","stages":[` +
	`{"id":"prepare","agent":"releaser","access":"read","goal":"Notas prontas"},` +
	`{"id":"publish","agent":"implementer","access":"write","goal":"Versão marcada"}],"next":[]}`

func readFlow(description, agent string) string {
	return `{"version":1,"description":"` + description + `","stages":[{"id":"look","agent":"` + agent + `","access":"read","goal":"Resposta"}],"next":[]}`
}

func (fixture delegationFixture) define(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(fixture.root, "knowledge", filepath.FromSlash(name))
	writeTestFile(t, path, content)
	return path
}

func (fixture delegationFixture) defineGlobal(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(fixture.home, ".cerne", filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filepath.Dir(path)), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, path, content)
	return path
}

// unsafeGlobal troca a coleção global de papéis por um arquivo comum, o que funciona em qualquer sistema.
func (fixture delegationFixture) unsafeGlobal(t *testing.T) {
	t.Helper()
	fixture.defineGlobal(t, "agents", "não é um diretório")
}

func TestCLIPipelineShowsFlowsRolesAndExecutors(t *testing.T) {
	fixture := newDelegationFixture(t)
	list := fixture.mustRun(t, "pipeline", "list")
	for _, expected := range []string{"question", "fix", "improvement", "idea", "analyst", "advisor", "[inicial]"} {
		if !strings.Contains(list, expected) {
			t.Errorf("lista sem %q", expected)
		}
	}
	if show := fixture.mustRun(t, "pipeline", "show", "question"); !strings.Contains(show, "este chat") || strings.Contains(show, "cerne delegate read --pipeline") {
		t.Errorf("sem ligação:\n%s", show)
	}
	fixture.mustRun(t, "runtime", "set", "analyst", "codex")
	show := fixture.mustRun(t, "pipeline", "show", "question")
	for _, expected := range []string{"Fluxo: question (inicial)", "1. analyze: analyst, só lê, codex (gpt-6-sol, medium), global", "cerne delegate read --pipeline question --stage analyze --task", "Pode propor em seguida: fix, improvement, idea", "How to conduct"} {
		if !strings.Contains(show, expected) {
			t.Errorf("fluxo sem %q:\n%s", expected, show)
		}
	}
	if role := fixture.mustRun(t, "pipeline", "role", "analyst"); !strings.HasPrefix(role, "Papel: analyst (inicial)\n") || !strings.Contains(role, "evidence") {
		t.Errorf("papel:\n%s", role)
	}
	for _, args := range [][]string{{"show", "absent"}, {"role", "absent"}} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"pipeline"}, args...)...); status != 1 || stdout != "" || !strings.Contains(stderr, "not-found") {
			t.Errorf("%v: %d %q %q", args, status, stdout, stderr)
		}
	}
	for _, args := range [][]string{{}, {"show"}, {"list", "x"}, {"show", "--x"}, {"x", "y"}, {"validate", "x"}} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"pipeline"}, args...)...); status != 2 || stdout != "" || stderr == "" {
			t.Errorf("%v: %d", args, status)
		}
	}
}

func TestCLIPipelineOriginsDependOnAcceptance(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.defineGlobal(t, "agents/auditor.md", roleDefinition("Papel global."))
	fixture.defineGlobal(t, "pipelines/question.json", readFlow("Fluxo global.", "auditor"))
	fixture.define(t, "agents/releaser.md", roleDefinition("SENTINEL papel."))
	fixture.define(t, "pipelines/release.json", releaseFlow)
	fixture.define(t, "pipelines/question.json", readFlow("SENTINEL fluxo.", "auditor"))

	status, list, stderr := fixture.run(t, fixture.root, nil, "pipeline", "list")
	if status != 0 || strings.Count(stderr, pendingNotice) != 1 || strings.Count(stderr, "\n") != 1 || !strings.Contains(stderr, "cerne triage accept") {
		t.Fatalf("antes do aceite: %d %q", status, stderr)
	}
	if strings.Contains(list+stderr, "SENTINEL") || strings.Contains(list+stderr, "release") || !strings.Contains(list, "[global] Fluxo global.") || !strings.Contains(list, "[global] Papel global.") || !strings.Contains(list, "[inicial]") {
		t.Errorf("antes do aceite:\n%s\n%s", list, stderr)
	}
	for _, args := range [][]string{{"pipeline", "show", "release"}, {"pipeline", "role", "releaser"}, {"runtime", "set", "releaser", "codex"}} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, args...); status != 1 || stdout != "" || !strings.Contains(stderr, "not-found") || strings.Count(stderr, pendingNotice) != 1 {
			t.Errorf("%v: %d %q %q", args, status, stdout, stderr)
		}
	}
	for _, args := range [][]string{{"pipeline", "show", "fix"}, {"pipeline", "role", "analyst"}, {"runtime", "list"}, {"runtime", "set", "analyst", "codex"}, {"triage", "status"}} {
		status, stdout, stderr := fixture.run(t, fixture.root, nil, args...)
		if status != 0 || strings.Count(stderr, pendingNotice) != 1 || strings.Contains(stdout, pendingNotice) || strings.Contains(stdout+stderr, "SENTINEL") || strings.Contains(stdout+stderr, "release") {
			t.Errorf("%v: %d %q %q", args, status, stdout, stderr)
		}
	}
	if _, _, stderr := fixture.run(t, fixture.root, []string{"CERNE_LANG=en"}, "pipeline", "list"); !strings.HasPrefix(stderr, "warning: this workspace has its own flows or roles") {
		t.Errorf("aviso em inglês: %q", stderr)
	}

	fixture.mustRun(t, "triage", "accept")
	status, list, stderr = fixture.run(t, fixture.root, nil, "pipeline", "list")
	if status != 0 || stderr != "" {
		t.Fatalf("depois do aceite: %d %q", status, stderr)
	}
	for _, expected := range []string{"[workspace] Publica uma versão.", "[workspace] SENTINEL fluxo.", "[workspace] SENTINEL papel.", "[global] Papel global.", "[inicial]"} {
		if !strings.Contains(list, expected) {
			t.Errorf("depois do aceite sem %q:\n%s", expected, list)
		}
	}
	if show := fixture.mustRun(t, "pipeline", "show", "release"); !strings.HasPrefix(show, "Fluxo: release (workspace)\n") || !strings.Contains(show, "1. prepare: releaser, só lê") {
		t.Errorf("fluxo próprio:\n%s", show)
	}
	if role := fixture.mustRun(t, "pipeline", "role", "releaser"); !strings.HasPrefix(role, "Papel: releaser (workspace)\n") || !strings.Contains(role, "Corpo do papel.") {
		t.Errorf("papel próprio:\n%s", role)
	}

	// O aceite vale para um workspace, não para a máquina.
	other := fixture
	other.root = initWorkspaceWithCLI(t, fixture.binary, t.TempDir(), "other")
	other.define(t, "pipelines/elsewhere.json", readFlow("SENTINEL outro.", "analyst"))
	if status, list, stderr := other.run(t, other.root, nil, "pipeline", "list"); status != 0 || strings.Count(stderr, pendingNotice) != 1 || strings.Contains(list, "elsewhere") || strings.Contains(list, "release") || !strings.Contains(list, "[global] Fluxo global.") {
		t.Errorf("outro workspace: %d %q\n%s", status, stderr, list)
	}
	if status, list, stderr := fixture.run(t, t.TempDir(), nil, "pipeline", "list"); status != 0 || stderr != "" || strings.Contains(list, "[workspace]") || !strings.Contains(list, "[global] Fluxo global.") {
		t.Errorf("fora de um workspace: %d %q\n%s", status, stderr, list)
	}
}

func TestCLIPipelineInvalidDefinitionDoesNotFallBack(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.defineGlobal(t, "pipelines/question.json", readFlow("Fluxo global.", "analyst"))
	fixture.define(t, "pipelines/question.json", `{"version":1}`)
	fixture.define(t, "agents/analyst.md", "---\nmodel: x\n---\nCorpo.\n")
	fixture.mustRun(t, "triage", "accept")

	status, list, stderr := fixture.run(t, fixture.root, nil, "pipeline", "list")
	if status != 0 || stderr != "" || !strings.Contains(list, "  question     [inválido]\n") || !strings.Contains(list, "  analyst      [inválido]\n") || !strings.Contains(list, "cerne pipeline validate") || !strings.Contains(list, "  advisor      [inicial] ") || strings.Contains(list, "Fluxo global.") {
		t.Errorf("lista: %d %q\n%s", status, stderr, list)
	}
	if _, list, _ := fixture.run(t, fixture.root, []string{"CERNE_LANG=en"}, "pipeline", "list"); !strings.Contains(list, "  question     [invalid]\n") {
		t.Errorf("lista em inglês:\n%s", list)
	}
	for code, args := range map[string][]string{"definition-invalid": {"show", "question"}, "definition-not-neutral": {"role", "analyst"}} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"pipeline"}, args...)...); status != 1 || stdout != "" || !strings.Contains(stderr, code) || !strings.Contains(stderr, filepath.Join(filepath.Base(fixture.root), "knowledge")) {
			t.Errorf("%v: %d %q %q", args, status, stdout, stderr)
		}
	}
}

func TestCLIPipelineValidate(t *testing.T) {
	fixture := newDelegationFixture(t)
	outside := t.TempDir()
	validate := func(directory string) (int, string, string) {
		t.Helper()
		return fixture.run(t, directory, nil, "pipeline", "validate")
	}
	for _, directory := range []string{fixture.root, outside} {
		if status, stdout, stderr := validate(directory); status != 0 || stdout != "Nenhuma definição própria para conferir; somente as iniciais estão em uso.\n" || stderr != "" {
			t.Errorf("sem definições: %d %q %q", status, stdout, stderr)
		}
	}
	fixture.defineGlobal(t, "agents/auditor.md", roleDefinition("Papel global."))
	fixture.define(t, "agents/releaser.md", roleDefinition("Papel próprio."))
	fixture.define(t, "pipelines/release.json", releaseFlow)
	// Nenhum aceite: validate confere tudo, sem repetir o aviso dos demais comandos.
	if status, stdout, stderr := validate(fixture.root); status != 0 || stdout != "Definições válidas. Papéis: 2; fluxos: 1.\n" || stderr != "" {
		t.Errorf("válidas: %d %q %q", status, stdout, stderr)
	}
	if status, stdout, stderr := fixture.run(t, fixture.root, []string{"CERNE_LANG=en"}, "pipeline", "validate"); status != 0 || stdout != "Valid definitions. Roles: 2; flows: 1.\n" || stderr != "" {
		t.Errorf("em inglês: %d %q %q", status, stdout, stderr)
	}
	fixture.define(t, "agents/broken.md", "---\nmodel: x\n---\nCorpo.\n")
	fixture.define(t, "pipelines/lost.json", readFlow("Cita papel inexistente.", "nobody"))
	if status, stdout, stderr := validate(outside); status != 0 || stdout != "Definições válidas. Papéis: 1; fluxos: 0.\n" || stderr != "" {
		t.Errorf("fora, com o workspace inválido: %d %q %q", status, stdout, stderr)
	}
	for range 2 {
		status, stdout, stderr := validate(fixture.root)
		if status != 1 || stdout != "" || strings.Count(stderr, "erro: ") != 2 || strings.Count(stderr, "correção: ") != 2 {
			t.Errorf("inválidas: %d %q %q", status, stdout, stderr)
		}
		for _, expected := range []string{"definition-not-neutral", "definition-invalid", "papel inexistente: nobody", filepath.Join("knowledge", "agents", "broken.md"), filepath.Join("knowledge", "pipelines", "lost.json")} {
			if !strings.Contains(stderr, expected) {
				t.Errorf("sem %q:\n%s", expected, stderr)
			}
		}
		fixture.mustRun(t, "triage", "accept")
	}
	fixture.defineGlobal(t, "pipelines/bad.json", "{")
	if status, stdout, stderr := validate(outside); status != 1 || stdout != "" || strings.Count(stderr, "erro: ") != 1 || !strings.Contains(stderr, filepath.Join(".cerne", "pipelines", "bad.json")) {
		t.Errorf("global inválida: %d %q %q", status, stdout, stderr)
	}
}

func TestCLIPipelineUnsafeKnowledgeAndCollection(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.unsafeGlobal(t)
	for _, args := range [][]string{{"list"}, {"show", "fix"}, {"validate"}} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"pipeline"}, args...)...); status != 1 || stdout != "" || !strings.Contains(stderr, "link simbólico") || strings.Contains(stderr, "missing message") {
			t.Errorf("%v: %d %q %q", args, status, stdout, stderr)
		}
	}
	if _, _, stderr := fixture.run(t, fixture.root, []string{"CERNE_LANG=en"}, "pipeline", "validate"); !strings.Contains(stderr, "is a symbolic link, is not a regular file or directory, or could not be read") {
		t.Errorf("em inglês: %q", stderr)
	}

	linked := newDelegationFixture(t)
	knowledge := filepath.Join(linked.root, "knowledge")
	moved := filepath.Join(t.TempDir(), "knowledge")
	if err := os.Rename(knowledge, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, knowledge); err != nil {
		t.Skipf("symlink indisponível: %v", err)
	}
	for _, args := range [][]string{{"pipeline", "list"}, {"pipeline", "validate"}, {"runtime", "list"}, {"runtime", "set", "analyst", "codex"}, {"triage", "accept"}} {
		if status, stdout, stderr := linked.run(t, linked.root, nil, args...); status != 1 || stdout != "" || !strings.Contains(stderr, "workspace-invalid") {
			t.Errorf("%v: %d %q %q", args, status, stdout, stderr)
		}
	}
	if status, stdout, stderr := linked.run(t, linked.root, nil, "triage", "status"); status != 1 || !strings.Contains(stdout, "Chats:") || strings.Count(stderr, "workspace-invalid") != 1 {
		t.Errorf("status: %d %q %q", status, stdout, stderr)
	}
}

func TestCLIDefinitionFileNamesAreNotEmittedRaw(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("o Windows não aceita caracteres de controle em nomes de arquivo")
	}
	fixture := newDelegationFixture(t)
	fixture.define(t, "agents/\x1b[31mred\nerro: falso.md", roleDefinition("Papel."))
	for _, args := range [][]string{{"pipeline", "validate"}, {"triage", "accept"}} {
		_, stdout, stderr := fixture.run(t, fixture.root, nil, args...)
		if output := stdout + stderr; strings.Contains(output, "\x1b") || strings.Contains(output, "\nerro: falso") || !strings.Contains(output, `\x1b[31mred\nerro: falso.md"`) {
			t.Errorf("%v: %q", args, output)
		}
	}
	// O nome não vira id, então a lista só pode apontar o comando que mostra o problema.
	if list := fixture.mustRun(t, "pipeline", "list"); strings.Contains(list, "red") || !strings.Contains(list, "cerne pipeline validate") {
		t.Errorf("lista: %q", list)
	}
}

func TestPrintable(t *testing.T) {
	for value, expected := range map[string]string{
		`C:\Users\José "x"\a b.md`: `C:\Users\José "x"\a b.md`, "stages[0].id": "stages[0].id",
		"a\nb": `"a\nb"`, "a\x1b[2J": `"a\x1b[2J"`, "a\u009b2J": `"a\u009b2J"`, "a\x9b2J": `"a\x9b2J"`,
	} {
		if got := printable(value); got != expected {
			t.Errorf("printable(%q) = %s; quero %s", value, got, expected)
		}
	}
}
