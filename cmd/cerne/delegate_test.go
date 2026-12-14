package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
)

// delegationFixture é um workspace com um codex simulado no PATH e HOME próprio.
type delegationFixture struct {
	binary, root, home string
	environment        []string
}

func newDelegationFixture(t *testing.T) delegationFixture {
	t.Helper()
	binary := buildCLI(t)
	fixture := delegationFixture{binary: binary, root: initWorkspaceWithCLI(t, binary, t.TempDir(), "example"), home: t.TempDir()}
	agent := filepath.Join(filepath.Dir(binary), "codex")
	if runtime.GOOS == "windows" {
		agent += ".exe"
	}
	if output, err := exec.Command("go", "build", "-o", agent, "./testdata/fakeagent").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v: %s", err, output)
	}
	environment := skillHomeEnvironment(fixture.home)
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "CERNE_DELEGATION"} {
		environment = removeEnvironment(environment, name)
	}
	environment = replaceEnvironment(environment, "CERNE_LANG", "pt-BR")
	fixture.environment = replaceEnvironment(environment, "PATH", filepath.Dir(binary)+string(os.PathListSeparator)+os.Getenv("PATH"))
	return fixture
}

func (fixture delegationFixture) run(t *testing.T, directory string, environment []string, args ...string) (int, string, string) {
	t.Helper()
	command := append([]string{}, fixture.environment...)
	return executeCLI(t, fixture.binary, directory, append(command, environment...), args...)
}

func (fixture delegationFixture) mustRun(t *testing.T, args ...string) string {
	t.Helper()
	status, stdout, stderr := fixture.run(t, fixture.root, nil, args...)
	if status != 0 {
		t.Fatalf("%v: status = %d\nstdout = %q\nstderr = %q", args, status, stdout, stderr)
	}
	return stdout
}

func TestCLIDelegateReadReturnsResultWithoutStoringIt(t *testing.T) {
	fixture := newDelegationFixture(t)
	read := []string{"delegate", "read", "--pipeline", "question", "--stage", "analyze"}
	task := "linha 1\n\"aspas\" $HOME `x` <SENTINEL>"

	status, stdout, stderr := fixture.run(t, fixture.root, nil, append(read, "--task", task)...)
	if status != 1 || stdout != "" || !strings.Contains(stderr, "role-unbound") {
		t.Fatalf("sem ligação: %d %q %q", status, stdout, stderr)
	}
	fixture.mustRun(t, "runtime", "set", "analyst", "codex", "--model", "m1")
	before := snapshotTree(t, fixture.root)
	status, stdout, stderr = fixture.run(t, filepath.Join(fixture.root, "source"), nil, append(read, "--task", task, "--ref", "knowledge/README.md")...)
	var result delegation.StepResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil || status != 0 || stderr != "" {
		t.Fatalf("%v: %d %q %q", err, status, stdout, stderr)
	}
	if result.Status != "completed" || result.Runtime != "codex" || result.Model != "m1" || !strings.Contains(result.Result, task) || !strings.Contains(result.Result, "README.md") || !strings.Contains(stdout, `"changes": []`) || !strings.Contains(stdout, "<SENTINEL>") {
		t.Fatalf("resultado = %s", stdout)
	}
	if after := snapshotTree(t, fixture.root); len(after) != len(before) {
		t.Fatal("workspace alterado")
	}
	for path := range snapshotTree(t, fixture.home) {
		if info, err := os.Stat(filepath.Join(fixture.home, path)); err == nil && info.Mode().IsRegular() && strings.Contains(readTestFile(t, filepath.Join(fixture.home, path)), "SENTINEL") {
			t.Errorf("conteúdo guardado em %s", path)
		}
	}
	if len(auditEntries(t, fixture.home)) != 1 {
		t.Fatal("quantidade de registros inesperada")
	}

	file := filepath.Join(t.TempDir(), "task.md")
	writeTestFile(t, file, "do arquivo")
	if status, stdout, _ := fixture.run(t, fixture.root, nil, append(read, "--task-file", file, "--demand", result.Demand)...); status != 0 || !strings.Contains(stdout, "do arquivo") || !strings.Contains(stdout, result.Demand) {
		t.Fatalf("arquivo: %d %s", status, stdout)
	}
}

func TestCLIDelegatePassesDefaultCodexModel(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.mustRun(t, "runtime", "set", "analyst", "codex")
	if list := fixture.mustRun(t, "runtime", "list"); !strings.Contains(list, "codex (gpt-6-sol), global") {
		t.Fatalf("runtime list sem modelo padrão:\n%s", list)
	}
	status, stdout, stderr := fixture.run(t, fixture.root, []string{"FAKE_AGENT=args"}, "delegate", "read", "--pipeline", "question", "--stage", "analyze", "--task", "x")
	var result delegation.StepResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil || status != 0 || stderr != "" {
		t.Fatalf("delegação: %v, %d, %q, %q", err, status, stdout, stderr)
	}
	if result.Model != delegation.DefaultCodexModel || !strings.Contains(result.Result, "-m gpt-6-sol") {
		t.Fatalf("modelo no resultado ou argumentos do runtime: %s", stdout)
	}
	entries := auditEntries(t, fixture.home)
	if len(entries) != 1 || !strings.Contains(readTestFile(t, filepath.Join(fixture.home, ".cerne", "audit", entries[0].Name())), `"model": "gpt-6-sol"`) {
		t.Fatal("registro sem modelo padrão")
	}
}

func TestCLIDelegateFailures(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.mustRun(t, "runtime", "set", "analyst", "codex")
	read := []string{"delegate", "read", "--pipeline", "question", "--stage", "analyze", "--task", "x"}
	for _, test := range []struct{ environment, status, stderr string }{
		{"FAKE_AGENT=fail", `"status": "failed"`, ""},
		{"FAKE_AGENT=write", `"status": "violation"`, ""},
		{"CERNE_DELEGATION=1", "", "nested-delegation"},
	} {
		status, stdout, stderr := fixture.run(t, fixture.root, []string{test.environment}, read...)
		if status != 1 || !strings.Contains(stdout, test.status) || !strings.Contains(stderr, test.stderr) || test.stderr != "" && stdout != "" {
			t.Errorf("%s: %d %q %q", test.environment, status, stdout, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(fixture.root, "source", "unexpected.txt")); err != nil {
		t.Fatalf("alteração foi revertida: %v", err)
	}
	if status, _, stderr := fixture.run(t, t.TempDir(), nil, read...); status != 1 || !strings.Contains(stderr, "workspace-not-found") {
		t.Errorf("fora do workspace: %d %q", status, stderr)
	}
	for _, args := range [][]string{
		{}, {"write"}, {"read"}, append(read[1:], "--authorized", "requested"), read[1 : len(read)-2], read[1 : len(read)-1],
		append(read[1:], "--task-file", "x"), append(read[1:], "--task", "y"), append(read[1:], "--timeout", "0"),
		append(read[1:], "--timeout", "241"), append(read[1:], "--repo", "--ref"), append(read[1:], "--unknown", "x"),
	} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"delegate"}, args...)...); status != 2 || stdout != "" || stderr == "" {
			t.Errorf("%v: %d %q %q", args, status, stdout, stderr)
		}
	}
}

func TestCLIDelegateWriteReportsChangesAndViolations(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.mustRun(t, "runtime", "set", "implementer", "codex")
	if show := fixture.mustRun(t, "pipeline", "show", "fix"); !strings.Contains(show, "cerne delegate write --pipeline fix --stage implement --authorized requested --task") {
		t.Errorf("fluxo sem o comando de escrita:\n%s", show)
	}
	extra := filepath.Join(filepath.Dir(fixture.root), "extra")
	gitOutput(t, filepath.Dir(fixture.root), "init", "-q", extra)
	fixture.mustRun(t, "link", extra, "--as", "extra")
	user := filepath.Join(extra, "user.txt")
	writeTestFile(t, user, "do usuário")

	write := []string{"delegate", "write", "--pipeline", "fix", "--stage", "implement", "--task", "x", "--repo", "extra"}
	for _, args := range [][]string{write, append(write[:len(write):len(write)], "--authorized", "yes")} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, args...); status != 2 || stdout != "" || !strings.Contains(stderr, "--authorized") {
			t.Errorf("%v: %d %q %q", args, status, stdout, stderr)
		}
	}
	write = append(write, "--authorized", "requested")

	status, stdout, stderr := fixture.run(t, fixture.root, []string{"FAKE_AGENT=write"}, write...)
	var result delegation.StepResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil || status != 0 || stderr != "" {
		t.Fatalf("%v: %d %q %q", err, status, stdout, stderr)
	}
	if len(result.Changes) != 1 || result.Changes[0] != (delegation.Change{Repository: "extra", Path: "unexpected.txt", Kind: "changed"}) || len(result.Violations) != 0 {
		t.Fatalf("resultado = %s", stdout)
	}

	status, stdout, _ = fixture.run(t, fixture.root, []string{"FAKE_AGENT=commit"}, append(write, "--demand", result.Demand)...)
	if status != 1 || !strings.Contains(stdout, `"status": "violation"`) || !strings.Contains(stdout, "commit-created") {
		t.Fatalf("commit: %d %s", status, stdout)
	}
	if gitOutput(t, extra, "log", "--format=%s") != "fake" || readTestFile(t, user) != "do usuário" {
		t.Fatal("o passo foi revertido ou o arquivo do usuário mudou")
	}
	status, stdout, stderr = fixture.run(t, fixture.root, nil, append(write, "--demand", result.Demand)...)
	if status != 1 || stdout != "" || !strings.Contains(stderr, "retry-limit") {
		t.Fatalf("terceira escrita: %d %q %q", status, stdout, stderr)
	}
}

func TestParseDelegateArgsAcceptsTaskStartingWithDash(t *testing.T) {
	request, _, ok := parseDelegateArgs([]string{"read", "--pipeline", "p", "--stage", "s", "--task", "- item", "--ref", "a", "--ref", "b", "--timeout", "5", "--repo", "api"})
	if !ok || request.Task != "- item" || len(request.References) != 2 || request.Timeout.Minutes() != 5 || request.Repository != "api" {
		t.Fatalf("%#v, %v", request, ok)
	}
}

func TestCLIDelegateInterruptionReportsAndRecords(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("o Windows não permite enviar sinal a outro processo; runtimeexec cobre o encerramento")
	}
	fixture := newDelegationFixture(t)
	fixture.mustRun(t, "runtime", "set", "analyst", "codex")
	command := exec.Command(fixture.binary, "delegate", "read", "--pipeline", "question", "--stage", "analyze", "--task", "x")
	command.Dir = fixture.root
	command.Env = append(append([]string{}, fixture.environment...), "FAKE_AGENT=sleep")
	var stdout strings.Builder
	command.Stdout = &stdout
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	audit := filepath.Join(fixture.home, ".cerne", "audit")
	for range 100 {
		if files, _ := filepath.Glob(filepath.Join(audit, "delegation-*.json")); len(files) == 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	if err := command.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err == nil || !strings.Contains(stdout.String(), `"status": "interrupted"`) {
		t.Fatalf("%v: %q", err, stdout.String())
	}
	files, _ := filepath.Glob(filepath.Join(audit, "delegation-*.json"))
	if len(files) != 1 || !strings.Contains(readTestFile(t, files[0]), `"status": "interrupted"`) {
		t.Fatalf("registro = %v", files)
	}
}
