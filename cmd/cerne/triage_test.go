package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func (fixture delegationFixture) hook(t *testing.T, directory, chat string, environment ...string) string {
	t.Helper()
	command := exec.Command(fixture.binary, "triage", "hook", "--runtime", chat)
	command.Dir = directory
	command.Env = append(append([]string{}, fixture.environment...), environment...)
	command.Stdin = strings.NewReader(`{"prompt":"SENTINEL"}`)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil || stderr.Len() != 0 {
		t.Fatalf("hook em %s: %v %q", directory, err, stderr.String())
	}
	// O Codex descarta como JSON inválido um texto que comece assim.
	if strings.HasPrefix(stdout.String(), "[") || strings.HasPrefix(stdout.String(), "{") {
		t.Errorf("saída seria lida como JSON: %q", stdout.String())
	}
	return stdout.String()
}

func TestCLITriageInstallUseAndUninstall(t *testing.T) {
	fixture := newDelegationFixture(t)
	settings := filepath.Join(fixture.home, ".claude", "settings.json")
	writeTestFile(t, settings, "{\n  \"theme\": \"dark\"\n}\n")
	if status := fixture.mustRun(t, "triage", "status"); strings.Count(status, "não instalada") != 2 {
		t.Errorf("estado inicial:\n%s", status)
	}
	for chat, files := range map[string][]string{
		"claude": {settings},
		"codex":  {filepath.Join(fixture.home, ".codex", "hooks.json"), filepath.Join(fixture.home, ".codex", "rules", "cerne.rules")},
	} {
		output := fixture.mustRun(t, "triage", "install", chat)
		for _, file := range files {
			if !strings.Contains(output, file) {
				t.Errorf("%s: %s não foi mostrado", chat, file)
			}
		}
		if strings.Contains(output, "/hooks") != (chat == "codex") {
			t.Errorf("%s: orientação de aprovação: %s", chat, output)
		}
		if output := fixture.mustRun(t, "triage", "install", chat); !strings.Contains(output, "já está instalada") {
			t.Errorf("%s: repetição: %s", chat, output)
		}
	}
	if status := fixture.mustRun(t, "triage", "status"); !strings.Contains(status, "aprove o hook com /hooks") || !strings.Contains(status, "triagem ligada") {
		t.Errorf("estado instalado:\n%s", status)
	}
	fixture.hook(t, fixture.root, "codex")
	if status := fixture.mustRun(t, "triage", "status"); !strings.Contains(status, "agiu pela última vez") {
		t.Errorf("estado em uso:\n%s", status)
	}
	writeTestFile(t, settings, strings.Replace(readTestFile(t, settings), "dark", "light", 1))
	for _, chat := range []string{"claude", "codex"} {
		fixture.mustRun(t, "triage", "uninstall", chat)
	}
	if content := readTestFile(t, settings); content != "{\n  \"theme\": \"light\"\n}\n" {
		t.Errorf("configuração final = %s", content)
	}
	if _, err := os.Stat(filepath.Join(fixture.home, ".codex", "hooks.json")); !os.IsNotExist(err) {
		t.Errorf("hooks.json permaneceu: %v", err)
	}
	if output := fixture.mustRun(t, "triage", "uninstall", "codex"); !strings.Contains(output, "não está instalada") {
		t.Errorf("remoção repetida: %s", output)
	}
}

func TestCLITriageHookActsOnlyInsideAnEnabledWorkspace(t *testing.T) {
	fixture := newDelegationFixture(t)
	nested := filepath.Join(fixture.root, "source", "deep", "dir")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{fixture.root, filepath.Join(fixture.root, "knowledge"), nested} {
		if output := fixture.hook(t, directory, "claude"); !strings.Contains(output, `workspace "example"`) || !strings.Contains(output, "- fix: ") {
			t.Errorf("%s: %q", directory, output)
		}
	}
	// Um idioma inválido faz o restante do CLI terminar com status 2, que bloquearia a mensagem.
	if output := fixture.hook(t, fixture.root, "claude", "CERNE_LANG=xx"); !strings.Contains(output, "- fix: ") {
		t.Errorf("idioma inválido: %q", output)
	}
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(outside, "knowledge"), 0o700); err != nil {
		t.Fatal(err)
	}
	if output := fixture.hook(t, outside, "claude"); output != "" {
		t.Errorf("fora do workspace: %q", output)
	}
	if output := fixture.hook(t, fixture.root, "claude", "CERNE_DELEGATION=1"); output != "" {
		t.Errorf("delegado: %q", output)
	}
	fixture.mustRun(t, "triage", "off")
	if output := fixture.hook(t, fixture.root, "claude"); output != "" {
		t.Errorf("desligada: %q", output)
	}
	fixture.mustRun(t, "triage", "on")
	if output := fixture.hook(t, fixture.root, "claude"); output == "" {
		t.Error("religada não agiu")
	}
	for path := range snapshotTree(t, fixture.home) {
		if file := filepath.Join(fixture.home, path); strings.Contains(path, "triage-seen") && strings.Contains(readTestFile(t, file), "SENTINEL") {
			t.Errorf("mensagem guardada em %s", path)
		}
	}
	writeTestFile(t, filepath.Join(fixture.root, "knowledge", "cerne.json"), "{")
	if output := fixture.hook(t, fixture.root, "claude"); !strings.Contains(output, "workspace-invalid") || !strings.Contains(output, "cerne triage status") || strings.Count(output, "\n") != 1 {
		t.Errorf("falha: %q", output)
	}
	if status, stdout, stderr := fixture.run(t, fixture.root, nil, "triage", "status"); status != 1 || !strings.Contains(stderr, "workspace-invalid") || stdout == "" {
		t.Errorf("diagnóstico: %d %q %q", status, stdout, stderr)
	}
}

func TestCLITriageRefusals(t *testing.T) {
	fixture := newDelegationFixture(t)
	for _, args := range [][]string{{}, {"install"}, {"install", "gemini"}, {"on", "x"}, {"x"}, {"accept"}} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"triage"}, args...)...); status != 2 || stdout != "" || stderr == "" {
			t.Errorf("%v: %d %q", args, status, stdout)
		}
	}
	other := buildCLI(t)
	if status, _, stderr := executeCLI(t, other, fixture.root, fixture.environment, "triage", "install", "claude"); status != 1 || !strings.Contains(stderr, "cerne-not-on-path") {
		t.Errorf("outro cerne no PATH: %d %q", status, stderr)
	}
	writeTestFile(t, filepath.Join(fixture.home, ".claude", "settings.json"), "// comentário\n{}")
	if status, _, stderr := fixture.run(t, fixture.root, nil, "triage", "install", "claude"); status != 1 || !strings.Contains(stderr, "chat-config-invalid") || !strings.Contains(stderr, "settings.json") {
		t.Errorf("configuração inválida: %d %q", status, stderr)
	}
	if status, _, stderr := fixture.run(t, t.TempDir(), nil, "triage", "off"); status != 1 || !strings.Contains(stderr, "workspace-not-found") {
		t.Errorf("off fora do workspace: %d %q", status, stderr)
	}
}
