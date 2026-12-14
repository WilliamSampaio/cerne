package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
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
