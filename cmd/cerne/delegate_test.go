package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
)

func TestSkillOfferRuntimesDeduplicatesDeclaredBuiltin(t *testing.T) {
	settings := delegation.Settings{Runtimes: map[string]delegation.CustomRuntime{
		"codex":  {Command: []string{"other-codex"}},
		"custom": {Command: []string{"custom-agent"}},
	}}
	runtimes := skillOfferRuntimes(settings)
	if len(runtimes) != 4 || !slices.Contains(runtimes, "custom") {
		t.Fatalf("runtimes = %v", runtimes)
	}
}

// delegationFixture é um workspace com um codex simulado no PATH e HOME próprio.
type delegationFixture struct {
	binary, root, home string
	environment        []string
}

func newDelegationFixture(t *testing.T) delegationFixture {
	t.Helper()
	binary := buildCLI(t)
	fixture := delegationFixture{binary: binary, root: initWorkspaceWithRepositoryCLI(t, binary, t.TempDir(), "example"), home: t.TempDir()}
	agent := filepath.Join(filepath.Dir(binary), "codex")
	if runtime.GOOS == "windows" {
		agent += ".exe"
	}
	installToolBinary(t, fakeAgentBinary, agent)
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
	if result.Usage == nil || *result.Usage != (delegation.Usage{InputTokens: 20, CachedInputTokens: 5, OutputTokens: 3}) {
		t.Fatalf("usage = %+v", result.Usage)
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
	if audit := readTestFile(t, filepath.Join(fixture.home, ".cerne", "audit", "delegation-"+result.ID+".json")); !strings.Contains(audit, `"input_tokens": 20`) {
		t.Fatal(audit)
	}

	file := filepath.Join(t.TempDir(), "task.md")
	writeTestFile(t, file, "do arquivo")
	if status, stdout, _ := fixture.run(t, fixture.root, nil, append(read, "--task-file", file, "--demand", result.Demand)...); status != 0 || !strings.Contains(stdout, "do arquivo") || !strings.Contains(stdout, result.Demand) {
		t.Fatalf("arquivo: %d %s", status, stdout)
	}
}

func TestCLIDelegateUsageUnknownAndFailure(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.mustRun(t, "runtime", "set", "analyst", "codex")
	for _, test := range []struct {
		mode, status string
		known        bool
	}{{"unknown", "completed", false}, {"fail", "failed", true}} {
		code, stdout, _ := fixture.run(t, fixture.root, []string{"FAKE_AGENT=" + test.mode}, "delegate", "read", "--pipeline", "question", "--stage", "analyze", "--task", "x")
		var result delegation.StepResult
		if err := json.Unmarshal([]byte(stdout), &result); err != nil {
			t.Fatal(err)
		}
		if result.Status != test.status || (result.Usage != nil) != test.known || (code == 0) != (test.status == "completed") {
			t.Fatalf("%s: %+v, %d", test.mode, result, code)
		}
		if strings.Contains(stdout, `"usage"`) != test.known {
			t.Fatal(stdout)
		}
		audit := readTestFile(t, filepath.Join(fixture.home, ".cerne", "audit", "delegation-"+result.ID+".json"))
		if strings.Contains(audit, `"usage"`) != test.known {
			t.Fatal(audit)
		}
	}
}

func TestCLIDelegateUsageLimitCauseBeforeAndAfterWrite(t *testing.T) {
	fixture := newDelegationFixture(t)
	for _, executable := range []string{"claude", "agy"} {
		name := executable
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		installToolBinary(t, fakeAgentBinary, filepath.Join(filepath.Dir(fixture.binary), name))
	}
	userFile := filepath.Join(fixture.root, "source", "user.txt")
	writeTestFile(t, userFile, "user change")
	for _, agent := range []string{"codex", "claude", "antigravity"} {
		t.Run(agent, func(t *testing.T) {
			fixture.mustRun(t, "runtime", "set", "analyst", agent)
			fixture.mustRun(t, "runtime", "set", "implementer", agent)
			for _, test := range []struct {
				mode    string
				args    []string
				changed bool
			}{
				{"quota", []string{"delegate", "read", "--pipeline", "question", "--stage", "analyze", "--task", "x"}, false},
				{"quota-write", []string{"delegate", "write", "--pipeline", "fix", "--stage", "implement", "--authorized", "requested", "--task", "x"}, true},
			} {
				code, stdout, stderr := fixture.run(t, fixture.root, []string{"FAKE_AGENT=" + test.mode}, test.args...)
				var result delegation.StepResult
				if err := json.Unmarshal([]byte(stdout), &result); err != nil || code != 1 || result.Status != "failed" || !strings.Contains(result.Error, "usage limit reached; returns at 18:00") {
					t.Fatalf("%s: %d %q (%v)", test.mode, code, stdout, err)
				}
				if !strings.Contains(stderr, delegation.ConductOnFailure) {
					t.Fatalf("%s: failure guidance missing from stderr:\n%s", test.mode, stderr)
				}
				if test.changed != (len(result.Changes) == 1 && result.Changes[0].Path == "partial.txt") {
					t.Fatalf("changes = %+v", result.Changes)
				}
				if got := readTestFile(t, userFile); got != "user change" {
					t.Fatalf("user file = %q", got)
				}
				if test.changed {
					if err := os.Remove(filepath.Join(fixture.root, "source", "partial.txt")); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func TestCLIDelegateAntigravityReadAndWrite(t *testing.T) {
	fixture := newDelegationFixture(t)
	name := "agy"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(fixture.binary), "codex"+strings.TrimPrefix(name, "agy")))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(fixture.binary), name), data, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ role, access, stage string }{
		{"analyst", "read", "investigate"},
		{"implementer", "write", "implement"},
	} {
		fixture.mustRun(t, "runtime", "set", test.role, "antigravity", "--model", "gemini-4-hydrogen-high")
		args := []string{"delegate", test.access, "--pipeline", "fix", "--stage", test.stage, "--task", "SENTINEL-AGY"}
		if test.access == "write" {
			args = append(args, "--authorized", "requested")
		}
		status, stdout, stderr := fixture.run(t, fixture.root, nil, args...)
		var result delegation.StepResult
		if err := json.Unmarshal([]byte(stdout), &result); err != nil || status != 0 || stderr != "" || result.Status != "completed" || result.Runtime != "antigravity" || result.Effort != "high" || !strings.Contains(result.Result, "SENTINEL-AGY") || strings.Join(result.Limits, " ") != "reads-not-contained" {
			t.Fatalf("%s: %d %q %q (%v)", test.access, status, stdout, stderr, err)
		}
		if record := readTestFile(t, filepath.Join(fixture.home, ".cerne", "audit", "delegation-"+result.ID+".json")); !strings.Contains(record, `"effort": "high"`) {
			t.Errorf("audit effort: %s", record)
		}
	}
}

func TestCLIDelegatePassesCodexDefaults(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.mustRun(t, "runtime", "set", "analyst", "codex")
	if list := fixture.mustRun(t, "runtime", "list"); !strings.Contains(list, "codex (gpt-6-sol, medium), global") {
		t.Fatalf("runtime list sem os padrões:\n%s", list)
	}
	status, stdout, stderr := fixture.run(t, fixture.root, []string{"FAKE_AGENT=args"}, "delegate", "read", "--pipeline", "question", "--stage", "analyze", "--task", "x")
	var result delegation.StepResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil || status != 0 || stderr != "" {
		t.Fatalf("delegação: %v, %d, %q, %q", err, status, stdout, stderr)
	}
	if result.Model != delegation.DefaultCodexModel || result.Effort != delegation.DefaultEffort || !strings.Contains(result.Result, "-m gpt-6-sol -c model_reasoning_effort=medium -]") {
		t.Fatalf("padrões no resultado ou argumentos do runtime: %s", stdout)
	}
	entries := auditEntries(t, fixture.home)
	if len(entries) != 1 {
		t.Fatalf("registros = %d", len(entries))
	}
	if record := readTestFile(t, filepath.Join(fixture.home, ".cerne", "audit", entries[0].Name())); !strings.Contains(record, `"model": "gpt-6-sol"`) || !strings.Contains(record, `"effort": "medium"`) {
		t.Fatal("registro sem os padrões")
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

func TestCLIDelegateThroughDeclaredRuntime(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.mustRun(t, "runtime", "add", "mine", "--", "codex", "--m={model}", "--in", "{repository}")
	fixture.mustRun(t, "runtime", "add", "by-file", "--", "codex", "{task_file}")
	fixture.mustRun(t, "runtime", "set", "analyst", "mine", "--model", "m1")
	fixture.mustRun(t, "runtime", "set", "implementer", "by-file")
	read := []string{"delegate", "read", "--pipeline", "question", "--stage", "analyze", "--task", "tarefa $HOME"}
	write := []string{"delegate", "write", "--pipeline", "fix", "--stage", "implement", "--authorized", "requested", "--task", "x"}
	expect := func(environment string, args ...string) delegation.StepResult {
		t.Helper()
		status, stdout, stderr := fixture.run(t, fixture.root, []string{environment}, args...)
		var result delegation.StepResult
		if err := json.Unmarshal([]byte(stdout), &result); err != nil || status != 0 || stderr != "" || result.Status != "completed" {
			t.Fatalf("%v: %d %q %q", err, status, stdout, stderr)
		}
		if strings.Join(result.Limits, " ") != "reads-not-contained shell-writes-not-contained" {
			t.Errorf("limites = %v", result.Limits)
		}
		return result
	}
	audit := func(result delegation.StepResult) string {
		t.Helper()
		return readTestFile(t, filepath.Join(fixture.home, ".cerne", "audit", "delegation-"+result.ID+".json"))
	}

	result := expect("FAKE_AGENT=", read...)
	if result.Runtime != "mine" || result.Model != "m1" || !strings.Contains(result.Result, "tarefa $HOME") {
		t.Errorf("leitura = %#v", result)
	}
	if record := audit(result); !strings.Contains(record, `"runtime": "mine"`) || !strings.Contains(record, `"model": "m1"`) || !strings.Contains(record, `"status": "completed"`) || strings.Contains(record, "tarefa") {
		t.Errorf("registro = %s", record)
	}
	if result := expect("FAKE_AGENT=args", read...); !strings.HasPrefix(result.Result, "[--m=m1 --in ") || !strings.HasSuffix(result.Result, "source]") {
		t.Errorf("argumentos = %q", result.Result)
	}

	result = expect("FAKE_AGENT=write", write...)
	// Com {task_file}, nada é enviado por stdin.
	if result.Runtime != "by-file" || result.Model != "" || result.Result != "<<>>" || len(result.Changes) != 1 || result.Changes[0].Path != "unexpected.txt" {
		t.Errorf("escrita = %#v", result)
	}
	if record := audit(result); !strings.Contains(record, `"runtime": "by-file"`) || !strings.Contains(record, `"access": "write"`) || !strings.Contains(record, "unexpected.txt") {
		t.Errorf("registro = %s", record)
	}
}

func TestCLIDelegateRefusesUnsafeHandEditedRuntimes(t *testing.T) {
	fixture := newDelegationFixture(t)
	read := []string{"delegate", "read", "--pipeline", "question", "--stage", "analyze", "--task", "x"}
	settings := func(command, binding string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(fixture.home, ".cerne"), 0o700); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, delegation.SettingsPath(fixture.home), `{"version":1,"bindings":{"analyst":{"runtime":"mine"`+binding+`}},"runtimes":{"mine":{"command":[`+command+`]}}}`)
	}
	// O executável existe no repositório, mas um caminho relativo não pode alcançá-lo.
	agent := "codex"
	if runtime.GOOS == "windows" {
		agent += ".exe"
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(fixture.binary), agent))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fixture.root, "source", agent), data, 0o700); err != nil {
		t.Fatal(err)
	}
	settings(`"./`+agent+`"`, "")
	if status, stdout, stderr := fixture.run(t, filepath.Join(fixture.root, "source"), nil, read...); status != 1 || stdout != "" || !strings.Contains(stderr, "runtime-unavailable") {
		t.Errorf("relativo: %d %q %q", status, stdout, stderr)
	}
	for _, test := range []struct{ command, binding, code string }{
		{`"codex","{model}"`, "", "runtime-model-required"},
		{`"codex"`, `,"model":"m"`, "runtime-model-unsupported"},
		{`"codex"`, `,"effort":"high"`, "runtime-effort-unsupported"},
	} {
		settings(test.command, test.binding)
		status, stdout, _ := fixture.run(t, fixture.root, []string{"FAKE_AGENT=write"}, read...)
		var result delegation.StepResult
		if err := json.Unmarshal([]byte(stdout), &result); err != nil || status != 1 || result.Status != "failed" || result.Error != test.code || len(result.Changes) != 0 {
			t.Errorf("%s: %v, %d %q", test.code, err, status, stdout)
		}
	}
}

func TestCLIDelegateUsesWorkspaceFlowAfterAccept(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.define(t, "agents/releaser.md", roleDefinition("Prepara versões."))
	fixture.define(t, "pipelines/release.json", releaseFlow)
	fixture.mustRun(t, "runtime", "set", "analyst", "codex")
	decode := func(stdout string) (result delegation.StepResult) {
		t.Helper()
		if err := json.Unmarshal([]byte(stdout), &result); err != nil {
			t.Fatalf("saída não é somente JSON: %v: %q", err, stdout)
		}
		return result
	}
	status, stdout, stderr := fixture.run(t, fixture.root, nil, "delegate", "read", "--pipeline", "question", "--stage", "analyze", "--task", "x")
	if result := decode(stdout); status != 0 || result.Status != "completed" || strings.Count(stderr, pendingNotice) != 1 || strings.Count(stderr, "\n") != 1 {
		t.Fatalf("com aviso: %d %q %q", status, stdout, stderr)
	}
	release := []string{"delegate", "read", "--pipeline", "release", "--stage", "prepare", "--task", "x"}
	if status, stdout, stderr := fixture.run(t, fixture.root, nil, release...); status != 1 || stdout != "" || !strings.Contains(stderr, "pipeline-not-found") {
		t.Fatalf("antes do aceite: %d %q %q", status, stdout, stderr)
	}
	fixture.mustRun(t, "triage", "accept")
	fixture.mustRun(t, "runtime", "set", "releaser", "codex")
	status, stdout, stderr = fixture.run(t, fixture.root, nil, release...)
	if result := decode(stdout); status != 0 || stderr != "" || result.Pipeline != "release" || result.Agent != "releaser" || result.Status != "completed" || !strings.Contains(result.Result, "Corpo do papel.") {
		t.Fatalf("depois do aceite: %d %q %q", status, stdout, stderr)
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
	if !strings.Contains(stdout.String(), `"usage"`) {
		t.Fatalf("usage absent: %s", stdout.String())
	}
	files, _ := filepath.Glob(filepath.Join(audit, "delegation-*.json"))
	if len(files) != 1 || !strings.Contains(readTestFile(t, files[0]), `"status": "interrupted"`) || !strings.Contains(readTestFile(t, files[0]), `"usage"`) {
		t.Fatalf("registro = %v", files)
	}
}

func TestCLIDelegateDefaultRepository(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.mustRun(t, "runtime", "set", "analyst", "codex", "--model", "m1")
	read := []string{"delegate", "read", "--pipeline", "question", "--stage", "analyze", "--task", "x"}

	api := filepath.Join(fixture.root, "api")
	if err := os.Mkdir(api, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, api, "init", "--quiet")
	fixture.mustRun(t, "link", "api")
	status, stdout, stderr := fixture.run(t, fixture.root, nil, read...)
	if status != 2 || stdout != "" || !strings.Contains(stderr, "repository-required") || !strings.Contains(stderr, "source, api") && !strings.Contains(stderr, "api, source") || !strings.Contains(stderr, "--repo") {
		t.Fatalf("dois repositórios: %d %q %q", status, stdout, stderr)
	}
	if status, stdout, stderr := fixture.run(t, fixture.root, nil, append(read, "--repo", "api")...); status != 0 {
		t.Fatalf("--repo api: %d %q %q", status, stdout, stderr)
	}

	fixture.mustRun(t, "unlink", "api")
	fixture.mustRun(t, "unlink", "source")
	status, stdout, stderr = fixture.run(t, fixture.root, nil, read...)
	if status != 1 || stdout != "" || !strings.Contains(stderr, "repository-none") || !strings.Contains(stderr, "cerne link") {
		t.Fatalf("sem repositórios: %d %q %q", status, stdout, stderr)
	}
}
