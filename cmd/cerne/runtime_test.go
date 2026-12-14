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
	if list := fixture.mustRun(t, "runtime", "list"); !strings.Contains(list, "claude, workspace") || !strings.Contains(list, "reviewer     este chat") {
		t.Errorf("no workspace:\n%s", list)
	}
	outside := t.TempDir()
	if status, list, _ := fixture.run(t, outside, nil, "runtime", "list"); status != 0 || !strings.Contains(list, "codex (m1), global") {
		t.Errorf("fora: %d\n%s", status, list)
	}
	fixture.mustRun(t, "runtime", "block", "claude")
	if list := fixture.mustRun(t, "runtime", "list"); strings.Count(list, "impedido neste workspace") != 2 {
		t.Errorf("bloqueio:\n%s", list)
	}
	fixture.mustRun(t, "runtime", "unblock", "claude")
	fixture.mustRun(t, "runtime", "unset", "analyst", "--workspace")
	if list := fixture.mustRun(t, "runtime", "list"); !strings.Contains(list, "codex (m1), global") {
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
	for _, args := range [][]string{{}, {"list", "x"}, {"set", "analyst"}, {"set", "analyst", "codex", "--model"}, {"unset", "analyst", "--model", "x"}, {"add", "x", "tool"}, {"add", "x", "--"}, {"block", "codex", "--workspace"}, {"x"}} {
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
	if list := fixture.mustRun(t, "runtime", "list"); !strings.Contains(list, "releaser     codex (gpt-6-sol), workspace") {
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

	for _, test := range []struct{ language, unknown, limit, unavailable string }{
		{"pt-BR", "não consegue limitar o que mine", "podem gravar fora do repositório", "ainda não é possível executar missing"},
		{"en", "cannot limit what mine", "can write outside the repository", "missing cannot be run yet"},
	} {
		environment := []string{"CERNE_LANG=" + test.language}
		status, stdout, stderr := fixture.run(t, fixture.root, environment, "runtime", "set", "analyst", "mine", "--model", "m")
		if status != 0 || stderr != "" || !strings.Contains(stdout, test.unknown) || strings.Contains(stdout, test.limit) {
			t.Errorf("%s declarado: %d %q %q", test.language, status, stdout, stderr)
		}
		if status, _, stderr := fixture.run(t, fixture.root, environment, "runtime", "set", "analyst", "missing"); status != 0 || !strings.Contains(stderr, test.unavailable) {
			t.Errorf("%s ausente: %d %q", test.language, status, stderr)
		}
		if _, stdout, _ := fixture.run(t, fixture.root, environment, "runtime", "set", "analyst", "gemini"); !strings.Contains(stdout, test.limit) {
			t.Errorf("%s gemini: %q", test.language, stdout)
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
