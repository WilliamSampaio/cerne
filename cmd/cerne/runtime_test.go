package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/localization"
)

func TestCLIRuntimeBindingsByScope(t *testing.T) {
	fixture := newDelegationFixture(t)
	if output := fixture.mustRun(t, "runtime", "set", "analyst", "codex", "--model", "m1"); !strings.Contains(output, "enviados ao fornecedor") || !strings.Contains(output, "fora do repositório") {
		t.Errorf("avisos ausentes: %q", output)
	}
	if output := fixture.mustRun(t, "runtime", "set", "analyst", "claude", "--workspace"); !strings.Contains(output, "podem gravar fora do repositório") {
		t.Errorf("aviso de escrita ausente: %q", output)
	}
	if list := fixture.mustRun(t, "runtime", "list"); !strings.Contains(list, "claude (medium), workspace") || !strings.Contains(list, "reviewer     este chat") {
		t.Errorf("no workspace:\n%s", list)
	}
	outside := t.TempDir()
	if status, list, _ := fixture.run(t, outside, nil, "runtime", "list"); status != 0 || !strings.Contains(list, "codex (m1, medium), global") {
		t.Errorf("fora: %d\n%s", status, list)
	}
	fixture.mustRun(t, "runtime", "block", "claude")
	if list := fixture.mustRun(t, "runtime", "list"); strings.Count(list, "impedido neste workspace") != 2 {
		t.Errorf("bloqueio:\n%s", list)
	}
	fixture.mustRun(t, "runtime", "unblock", "claude")
	fixture.mustRun(t, "runtime", "unset", "analyst", "--workspace")
	if list := fixture.mustRun(t, "runtime", "list"); !strings.Contains(list, "codex (m1, medium), global") {
		t.Errorf("após remover:\n%s", list)
	}
	if content := readTestFile(t, filepath.Join(fixture.root, "knowledge", "cerne.json")); strings.Contains(content, "codex") {
		t.Error("ligação gravada no knowledge")
	}

	if output := fixture.mustRun(t, "runtime", "add", "mine", "--", "tool", "--flag", "{task_file}"); !strings.Contains(output, "não consegue limitar") {
		t.Errorf("aviso ausente: %q", output)
	}
	settings, err := delegation.LoadSettings(fixture.home)
	if err != nil || strings.Join(settings.Runtimes["mine"].Command, " ") != "tool --flag {task_file}" {
		t.Fatalf("declarado = %#v, %v", settings.Runtimes, err)
	}
	fixture.mustRun(t, "runtime", "remove", "mine")
}

func TestCLIRuntimeModels(t *testing.T) {
	fixture := newDelegationFixture(t)
	for _, name := range []string{"claude", "agy"} {
		installFakeModelTool(t, fixture, name)
	}
	env := []string{"FAKE_AGENT=models", "CERNE_LANG=en"}
	status, stdout, stderr := fixture.run(t, fixture.root, env, "runtime", "models")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "default") || !strings.Contains(stdout, "claude-opus-5-5") || !strings.Contains(stdout, "gpt-6-sol") || !strings.Contains(stdout, "gemini-4-hydrogen-high") || strings.Contains(stdout, "hidden") || strings.Contains(stdout, "secret@example.invalid") {
		t.Fatalf("all: %d %q %q", status, stdout, stderr)
	}
	if a, b, c := strings.Index(stdout, "antigravity\n"), strings.Index(stdout, "claude\n"), strings.Index(stdout, "codex\n"); !(a < b && b < c) {
		t.Errorf("order: %q", stdout)
	}
	status, stdout, stderr = fixture.run(t, fixture.root, env, "runtime", "models", "claude")
	if status != 0 || stderr != "" || strings.Contains(stdout, "codex") || !strings.Contains(stdout, "default") {
		t.Errorf("one: %d %q %q", status, stdout, stderr)
	}
	fixture.mustRun(t, "runtime", "set", "analyst", "claude", "--model", "default")
	fixture.mustRun(t, "runtime", "add", "mine", "--", "codex", "{model}")
	fixture.mustRun(t, "runtime", "add", "missing", "--", "cerne-absent-tool")
	status, stdout, stderr = fixture.run(t, fixture.root, env, "runtime", "models")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "mine\n") || !strings.Contains(stdout, "does not list models") || !strings.Contains(stdout, "missing\n") || !strings.Contains(stdout, "not installed") {
		t.Errorf("partial: %d %q %q", status, stdout, stderr)
	}
	fixture.mustRun(t, "runtime", "block", "claude")
	status, stdout, stderr = fixture.run(t, fixture.root, env, "runtime", "models", "claude")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "blocked") {
		t.Errorf("blocked: %d %q %q", status, stdout, stderr)
	}
	status, stdout, stderr = fixture.run(t, t.TempDir(), env, "runtime", "models", "claude")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "default") {
		t.Errorf("outside: %d %q %q", status, stdout, stderr)
	}
	status, stdout, stderr = fixture.run(t, fixture.root, env, "runtime", "models", "unknown")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "runtime-not-found") || !strings.Contains(stderr, "cerne runtime list") {
		t.Errorf("unknown: %d %q %q", status, stdout, stderr)
	}
	status, stdout, stderr = fixture.run(t, fixture.root, env, "runtime", "models", "claude", "codex")
	if status != 2 || stdout != "" || !strings.Contains(stderr, "usage") {
		t.Errorf("usage: %d %q %q", status, stdout, stderr)
	}
	status, stdout, stderr = fixture.run(t, fixture.root, []string{"FAKE_AGENT=models-fail", "CERNE_LANG=en"}, "runtime", "models", "codex")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "signed in") || strings.Contains(stderr, "secret@example.invalid") {
		t.Errorf("failure: %d %q %q", status, stdout, stderr)
	}
	status, stdout, stderr = fixture.run(t, fixture.root, []string{"FAKE_AGENT=models-fail", "CERNE_LANG=en"}, "runtime", "models")
	if status != 1 || stderr != "" || !strings.Contains(stdout, "could not list models") || strings.Contains(stdout, "secret@example.invalid") {
		t.Errorf("all failed: %d %q %q", status, stdout, stderr)
	}
	for path := range snapshotTree(t, fixture.home) {
		content, _ := os.ReadFile(filepath.Join(fixture.home, path))
		if strings.Contains(string(content), "secret@example.invalid") {
			t.Errorf("secret in %s", path)
		}
	}
}

func installFakeModelTool(t *testing.T, fixture delegationFixture, name string) {
	t.Helper()
	target := filepath.Join(filepath.Dir(fixture.binary), name)
	if filepath.Ext(fixture.binary) == ".exe" {
		target += ".exe"
	}
	installToolBinary(t, fakeAgentBinary, target)
}

func TestCLIRuntimeEffort(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.mustRun(t, "runtime", "add", "with", "--", "tool", "{effort}")
	fixture.mustRun(t, "runtime", "add", "without", "--", "tool")
	for _, test := range []struct {
		args         []string
		want, stored string
	}{
		{[]string{"analyst", "codex"}, "codex (gpt-6-sol, medium), global", ""},
		{[]string{"analyst", "codex", "--effort", "low"}, "codex (gpt-6-sol, low), global", "low"},
		{[]string{"--effort", "high", "analyst", "--model", "m1", "codex"}, "codex (m1, high), global", "high"},
		{[]string{"analyst", "--model", "m1", "codex", "--effort", "xhigh"}, "codex (m1, xhigh), global", "xhigh"},
		{[]string{"analyst", "claude"}, "claude (medium), global", ""},
		{[]string{"analyst", "with"}, "with (medium), global", ""},
		{[]string{"analyst", "with", "--effort", "medium"}, "with (medium), global", "medium"},
		{[]string{"analyst", "antigravity", "--model", "m1"}, "antigravity (m1, medium), global", ""},
		{[]string{"analyst", "antigravity", "--model", "gemini-4-hydrogen-xhigh"}, "antigravity (gemini-4-hydrogen-xhigh), global", ""},
		{[]string{"analyst", "antigravity"}, "antigravity (medium), global", ""},
		{[]string{"analyst", "without"}, "without, global", ""},
		{[]string{"--workspace", "--effort", "max", "analyst", "claude"}, "claude (max), workspace", ""},
	} {
		fixture.mustRun(t, append([]string{"runtime", "set"}, test.args...)...)
		for _, display := range [][]string{{"runtime", "list"}, {"pipeline", "show", "question"}, {"triage", "status"}} {
			if output := fixture.mustRun(t, display...); !strings.Contains(output, " "+test.want+"\n") {
				t.Errorf("%v: %v sem %q:\n%s", test.args, display, test.want, output)
			}
		}
		settings, err := delegation.LoadSettings(fixture.home)
		if err != nil || settings.Bindings["analyst"].Effort != test.stored {
			t.Errorf("%v: gravado = %#v, %v", test.args, settings.Bindings, err)
		}
	}
	before := readTestFile(t, delegation.SettingsPath(fixture.home))
	for _, language := range []string{"pt-BR", "en"} {
		text := localizedFailure(localizer{language: localization.Language(language)}, "delegation", "runtime-effort-unsupported", "", "").Cause
		for _, runtime := range []string{"without"} {
			status, stdout, stderr := fixture.run(t, fixture.root, []string{"CERNE_LANG=" + language}, "runtime", "set", "analyst", runtime, "--effort", "high")
			if status != 1 || stdout != "" || !strings.Contains(stderr, "runtime-effort-unsupported") || !strings.Contains(stderr, text) || !strings.Contains(stderr, runtime) {
				t.Errorf("%s %s: %d %q %q", language, runtime, status, stdout, stderr)
			}
		}
	}
	if readTestFile(t, delegation.SettingsPath(fixture.home)) != before {
		t.Error("recusa alterou as configurações")
	}
}

func TestCLIRuntimeAntigravityEffortDisplay(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.mustRun(t, "runtime", "add", "mine", "--", "tool", "{model}", "{effort}")
	for _, test := range []struct {
		runtime, model, want string
	}{
		{"antigravity", "gemini-4-hydrogen-high", "antigravity (gemini-4-hydrogen-high), global"},
		{"antigravity", "gemini-4-hydrogen", "antigravity (gemini-4-hydrogen, medium), global"},
		{"codex", "gpt-high", "codex (gpt-high, medium), global"},
		{"mine", "custom-high", "mine (custom-high, medium), global"},
	} {
		fixture.mustRun(t, "runtime", "set", "analyst", test.runtime, "--model", test.model)
		for _, language := range []string{"pt-BR", "en"} {
			for _, command := range [][]string{{"runtime", "list"}, {"pipeline", "show", "question"}} {
				status, output, stderr := fixture.run(t, fixture.root, []string{"CERNE_LANG=" + language}, command...)
				if status != 0 || stderr != "" || !strings.Contains(output, " "+test.want+"\n") {
					t.Errorf("%s %v %s: %d %q %q", language, command, test.runtime, status, output, stderr)
				}
			}
		}
	}
}

func TestCLIRuntimeAntigravityEffortConflict(t *testing.T) {
	fixture := newDelegationFixture(t)
	model := "gemini-4-hydrogen-xhigh"
	for _, language := range []string{"pt-BR", "en"} {
		status, stdout, stderr := fixture.run(t, fixture.root, []string{"CERNE_LANG=" + language}, "runtime", "set", "analyst", "antigravity", "--model", model, "--effort", "high")
		message := localizedFailure(localizer{language: localization.Language(language)}, "delegation", "runtime-effort-conflict", "", "").Cause
		if status != 1 || stdout != "" || !strings.Contains(stderr, "runtime-effort-conflict") || !strings.Contains(stderr, model) || !strings.Contains(stderr, message) {
			t.Errorf("%s: %d %q %q", language, status, stdout, stderr)
		}
	}
	if _, err := os.Stat(delegation.SettingsPath(fixture.home)); !os.IsNotExist(err) {
		t.Error("conflict wrote settings")
	}
}

func TestCLIRuntimeRefusals(t *testing.T) {
	fixture := newDelegationFixture(t)
	for code, args := range map[string][]string{
		"agent-not-found":   {"set", "absent", "codex"},
		"runtime-not-found": {"set", "analyst", "absent"},
		"runtime-exists":    {"add", "codex", "--", "x"},
	} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"runtime"}, args...)...); status != 1 || stdout != "" || !strings.Contains(stderr, code) {
			t.Errorf("%s: %d %q %q", code, status, stdout, stderr)
		}
	}
	if status, _, stderr := fixture.run(t, t.TempDir(), nil, "runtime", "set", "analyst", "codex", "--workspace"); status != 1 || !strings.Contains(stderr, "workspace-not-found") {
		t.Errorf("fora do workspace: %d %q", status, stderr)
	}
	if _, err := os.Stat(delegation.SettingsPath(fixture.home)); !os.IsNotExist(err) {
		t.Error("recusa gravou configuração")
	}
	for _, args := range [][]string{{}, {"list", "x"}, {"set", "analyst"}, {"set", "analyst", "codex", "--model"},
		{"set", "analyst", "codex", "--effort"}, {"set", "analyst", "codex", "--effort", ""}, {"set", "analyst", "codex", "--effort", "extreme"}, {"set", "analyst", "codex", "--effort", "High"},
		{"set", "analyst", "codex", "--effort", "--workspace"}, {"set", "analyst", "codex", "--effort", "low", "--effort", "low"}, {"unset", "analyst", "--effort", "low"}, {"list", "--effort", "low"},
		{"unset", "analyst", "--model", "x"}, {"add", "x", "tool"}, {"add", "x", "--"}, {"block", "codex", "--workspace"}, {"x"}} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"runtime"}, args...)...); status != 2 || stdout != "" || stderr == "" {
			t.Errorf("%v: %d %q", args, status, stdout)
		}
	}
}

func TestCLIRuntimeUsesAcceptedRolesOnlyWhenNeeded(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.define(t, "agents/releaser.md", roleDefinition("Prepara versões."))
	fixture.mustRun(t, "triage", "accept")
	fixture.mustRun(t, "runtime", "set", "releaser", "codex", "--workspace")
	if list := fixture.mustRun(t, "runtime", "list"); !strings.Contains(list, "releaser     codex (gpt-6-sol, medium), workspace") {
		t.Errorf("papel do workspace:\n%s", list)
	}
	if status, _, stderr := fixture.run(t, t.TempDir(), nil, "runtime", "set", "releaser", "codex"); status != 1 || !strings.Contains(stderr, "agent-not-found") {
		t.Errorf("fora do workspace: %d %q", status, stderr)
	}

	// Sem definições utilizáveis, ainda é possível desfazer escolhas e impedir um runtime.
	fixture.unsafeGlobal(t)
	for _, args := range [][]string{{"unset", "releaser", "--workspace"}, {"block", "codex"}, {"unblock", "codex"}, {"add", "mine", "--", "tool"}, {"remove", "mine"}} {
		if status, _, stderr := fixture.run(t, fixture.root, nil, append([]string{"runtime"}, args...)...); status != 0 || stderr != "" {
			t.Errorf("%v: %d %q", args, status, stderr)
		}
	}
	for _, args := range [][]string{{"list"}, {"set", "analyst", "codex"}} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"runtime"}, args...)...); status != 1 || stdout != "" || !strings.Contains(stderr, "definition-invalid") {
			t.Errorf("%v: %d %q %q", args, status, stdout, stderr)
		}
	}
}

func TestCLIRuntimeDeclaredAvailabilityAndNotices(t *testing.T) {
	fixture := newDelegationFixture(t)
	// O agente simulado se chama codex; aqui ele é o executável de um runtime declarado.
	fixture.mustRun(t, "runtime", "add", "mine", "--", "codex", "{model}")
	fixture.mustRun(t, "runtime", "add", "missing", "--", "cerne-absent-tool")
	lines := func() map[string]string {
		states := map[string]string{}
		for _, line := range strings.Split(fixture.mustRun(t, "runtime", "list"), "\n") {
			if name, state, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
				if _, repeated := states[name]; repeated {
					t.Errorf("%s repetido na lista", name)
				}
				states[name] = strings.TrimSpace(state)
			}
		}
		return states
	}
	if states := lines(); states["mine"] != "disponível" || states["missing"] == "disponível" || states["missing"] == "" {
		t.Errorf("estados = %v", states)
	}

	for _, test := range []struct{ language, unknown, readLimit, writeLimit, unavailable string }{
		{"pt-BR", "não consegue limitar o que mine", "consegue ler arquivos fora do repositório", "podem gravar fora do repositório", "ainda não é possível executar missing"},
		{"en", "cannot limit what mine", "can read files outside the repository", "can write outside the repository", "missing cannot be run yet"},
	} {
		environment := []string{"CERNE_LANG=" + test.language}
		status, stdout, stderr := fixture.run(t, fixture.root, environment, "runtime", "set", "analyst", "mine", "--model", "m")
		if status != 0 || stderr != "" || !strings.Contains(stdout, test.unknown) || strings.Contains(stdout, test.writeLimit) {
			t.Errorf("%s declarado: %d %q %q", test.language, status, stdout, stderr)
		}
		if status, _, stderr := fixture.run(t, fixture.root, environment, "runtime", "set", "analyst", "missing"); status != 0 || !strings.Contains(stderr, test.unavailable) {
			t.Errorf("%s ausente: %d %q", test.language, status, stderr)
		}
		if _, stdout, _ := fixture.run(t, fixture.root, environment, "runtime", "set", "analyst", "antigravity"); !strings.Contains(stdout, test.readLimit) || strings.Contains(stdout, test.writeLimit) {
			t.Errorf("%s antigravity: %q", test.language, stdout)
		}
		for code, args := range map[string][]string{
			"runtime-model-required":    {"set", "analyst", "mine"},
			"runtime-model-unsupported": {"set", "analyst", "missing", "--model", "m"},
			"runtime-invalid":           {"add", "other", "--", "./tool"},
		} {
			messages := localizer{language: localization.Language(test.language)}
			text := localizedFailure(messages, "delegation", code, code, "").Cause
			if status, stdout, stderr := fixture.run(t, fixture.root, environment, append([]string{"runtime"}, args...)...); status != 1 || stdout != "" || !strings.Contains(stderr, code) || !strings.Contains(stderr, text) {
				t.Errorf("%s %s: %d %q %q", test.language, code, status, stdout, stderr)
			}
		}
	}

	// Editado à mão, um nome pronto não muda de comando nem aparece duas vezes.
	writeTestFile(t, delegation.SettingsPath(fixture.home), `{"version":1,"runtimes":{"codex":{"command":["cerne-absent-tool"]}}}`)
	if states := lines(); states["codex"] != "disponível" {
		t.Errorf("estados = %v", states)
	}
}
