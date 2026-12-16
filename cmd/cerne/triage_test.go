package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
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

// chatDirectories diz, por chat, a variável do diretório, o arquivo do hook e o diretório padrão.
var chatDirectories = map[string]struct{ variable, file, standard string }{
	"claude": {"CLAUDE_CONFIG_DIR", "settings.json", ".claude"},
	"codex":  {"CODEX_HOME", "hooks.json", ".codex"},
}

func TestCLITriageUsesTheInstalledDirectory(t *testing.T) {
	fixture := newDelegationFixture(t)
	for chat, names := range chatDirectories {
		t.Run(chat, func(t *testing.T) {
			custom, other := filepath.Join(t.TempDir(), "x"), filepath.Join(t.TempDir(), "y")
			standard := filepath.Join(fixture.home, names.standard)
			hook := filepath.Join(custom, names.file)
			inCustom, inOther := []string{names.variable + "=" + custom}, []string{names.variable + "=" + other}
			for name, later := range map[string][]string{"sem a variável": nil, "com outra variável": inOther} {
				if status, _, stderr := fixture.run(t, fixture.root, inCustom, "triage", "install", chat); status != 0 {
					t.Fatalf("instalação: %d %q", status, stderr)
				}
				if settings, err := delegation.LoadSettings(fixture.home); err != nil || settings.Installations[chat].Directory != custom {
					t.Errorf("gravado = %#v, %v", settings.Installations[chat], err)
				}
				if _, output, _ := fixture.run(t, fixture.root, later, "triage", "status"); !strings.Contains(output, "instalada; ainda não agiu") || strings.Contains(output, "configuração alterada") {
					t.Errorf("estado %s:\n%s", name, output)
				}

				record, content := readTestFile(t, delegation.SettingsPath(fixture.home)), readTestFile(t, hook)
				status, stdout, stderr := fixture.run(t, fixture.root, later, "triage", "install", chat)
				if status != 1 || stdout != "" || !strings.Contains(stderr, "chat-installed-elsewhere") || !strings.Contains(stderr, custom) || !strings.Contains(stderr, "cerne triage uninstall") {
					t.Errorf("instalação %s: %d %q %q", name, status, stdout, stderr)
				}
				if readTestFile(t, delegation.SettingsPath(fixture.home)) != record || readTestFile(t, hook) != content {
					t.Errorf("a recusa %s alterou arquivos", name)
				}

				if status, stdout, stderr := fixture.run(t, fixture.root, later, "triage", "uninstall", chat); status != 0 || !strings.Contains(stdout, "Triagem removida") {
					t.Errorf("remoção %s: %d %q %q", name, status, stdout, stderr)
				}
				if _, err := os.Stat(hook); !os.IsNotExist(err) {
					t.Errorf("remoção %s: o hook permaneceu: %v", name, err)
				}
				for _, untouched := range []string{other, standard} {
					if _, err := os.Stat(untouched); !os.IsNotExist(err) {
						t.Errorf("%s: %s foi criado: %v", name, untouched, err)
					}
				}
				// Depois da remoção, a variável volta a valer.
				if status, stdout, stderr := fixture.run(t, fixture.root, inCustom, "triage", "uninstall", chat); status != 0 || !strings.Contains(stdout, "não está instalada") {
					t.Errorf("remoção repetida: %d %q %q", status, stdout, stderr)
				}
			}
		})
	}
}

// Um registro da versão anterior não tem o diretório.
func TestCLITriageKeepsRecordsWithoutDirectory(t *testing.T) {
	fixture := newDelegationFixture(t)
	for chat, names := range chatDirectories {
		t.Run(chat, func(t *testing.T) {
			custom, other := filepath.Join(t.TempDir(), "x"), filepath.Join(t.TempDir(), "y")
			inCustom, inOther := []string{names.variable + "=" + custom}, []string{names.variable + "=" + other}
			run := func(expected string, environment []string, args ...string) {
				t.Helper()
				if status, stdout, stderr := fixture.run(t, fixture.root, environment, append([]string{"triage"}, args...)...); status != 0 || !strings.Contains(stdout, expected) {
					t.Fatalf("%v: %d %q %q", args, status, stdout, stderr)
				}
			}
			forget := func() {
				t.Helper()
				if err := delegation.UpdateSettings(fixture.home, func(settings *delegation.Settings) error {
					installation := settings.Installations[chat]
					installation.Directory = ""
					settings.Installations[chat] = installation
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			recorded := func(expected string) {
				t.Helper()
				if settings, err := delegation.LoadSettings(fixture.home); err != nil || settings.Installations[chat].Directory != expected {
					t.Fatalf("gravado = %#v, %v", settings.Installations[chat], err)
				}
			}

			run("Triagem instalada", inCustom, "install", chat)
			forget()
			run("instalada; ainda não agiu", inCustom, "status")
			run("Triagem removida", inCustom, "uninstall", chat)
			if _, err := os.Stat(filepath.Join(custom, names.file)); !os.IsNotExist(err) {
				t.Errorf("o hook permaneceu: %v", err)
			}

			run("Triagem instalada", nil, "install", chat)
			recorded(filepath.Join(fixture.home, names.standard))
			forget()
			run("já está instalada", nil, "install", chat)
			recorded(filepath.Join(fixture.home, names.standard))
			forget()
			run("Triagem instalada", inOther, "install", chat)
			recorded(other)
			run("Triagem removida", nil, "uninstall", chat)
		})
	}
}

func TestCLITriageHookActsOnlyInsideAnEnabledWorkspace(t *testing.T) {
	fixture := newDelegationFixture(t)
	nested := filepath.Join(fixture.root, "source", "deep", "dir")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{fixture.root, filepath.Join(fixture.root, "knowledge"), nested} {
		if output := fixture.hook(t, directory, "claude"); !strings.Contains(output, `Cerne triage. You are in the Cerne workspace "example".`) || !strings.Contains(output, "- fix: ") {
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
	for _, args := range [][]string{{}, {"install"}, {"install", "gemini"}, {"on", "x"}, {"x"}, {"accept", "x"}} {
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
	for _, action := range []string{"off", "accept"} {
		if status, _, stderr := fixture.run(t, t.TempDir(), nil, "triage", action); status != 1 || !strings.Contains(stderr, "workspace-not-found") {
			t.Errorf("%s fora do workspace: %d %q", action, status, stderr)
		}
	}
}

func TestCLITriageAcceptListsAndRecords(t *testing.T) {
	fixture := newDelegationFixture(t)
	fixture.defineGlobal(t, "agents/auditor.md", roleDefinition("Papel global."))
	fixture.define(t, "agents/releaser.md", roleDefinition("Prepara versões."))
	fixture.define(t, "agents/broken.md", "sem cabeçalho")
	fixture.define(t, "pipelines/release.json", releaseFlow)
	fixture.define(t, "pipelines/explain.json", readFlow("Explica o projeto.", "auditor"))
	fixture.define(t, "pipelines/lost.json", readFlow("Cita papel inexistente.", "nobody"))
	fixture.mustRun(t, "runtime", "block", "claude")
	before := fixture.hook(t, fixture.root, "claude")
	if strings.Count(before, "cerne triage accept") != 1 || strings.Contains(before, "release") || strings.Contains(before, "Publica") || strings.Contains(before, "explain") {
		t.Errorf("hook antes do aceite: %q", before)
	}

	output := fixture.mustRun(t, "triage", "accept")
	for _, expected := range []string{
		"  release   [escreve] Publica uma versão.\n", "  explain   [só lê] Explica o projeto.\n", "  lost      [inválido, só lê] Cita papel inexistente.\n",
		"  releaser  Prepara versões.\n", "\nInválidos", "o aceite é por workspace",
		filepath.Join("knowledge", "pipelines", "release.json"), filepath.Join("knowledge", "pipelines", "explain.json"),
		filepath.Join("knowledge", "agents", "releaser.md"), filepath.Join("knowledge", "agents", "broken.md"),
	} {
		if !strings.Contains(output, expected) {
			t.Errorf("aceite sem %q:\n%s", expected, output)
		}
	}
	for _, unexpected := range []string{"auditor", "question", "analyst", fixture.root + string(filepath.Separator) + "knowledge"} {
		if strings.Contains(output, unexpected) {
			t.Errorf("aceite com %q:\n%s", unexpected, output)
		}
	}
	settings, err := delegation.LoadSettings(fixture.home)
	entry := settings.Workspaces[delegation.CanonicalRoot(fixture.root)]
	if err != nil || len(settings.Workspaces) != 1 || !entry.Accepted || len(entry.Blocked) != 1 {
		t.Fatalf("gravado = %#v, %v", settings, err)
	}
	if after := fixture.hook(t, fixture.root, "claude"); !strings.Contains(after, "- release: Publica uma versão.") || strings.Contains(after, "cerne triage accept") {
		t.Errorf("hook depois do aceite: %q", after)
	}

	saved := readTestFile(t, delegation.SettingsPath(fixture.home))
	if output := fixture.mustRun(t, "triage", "accept"); !strings.Contains(output, "[escreve] Publica uma versão.") || !strings.Contains(output, "nada mudou") {
		t.Errorf("repetição:\n%s", output)
	}
	if _, output, _ := fixture.run(t, fixture.root, []string{"CERNE_LANG=en"}, "triage", "accept"); !strings.Contains(output, "  release   [writes] ") || !strings.Contains(output, "[invalid, reads only]") || !strings.Contains(output, "nothing changed") {
		t.Errorf("em inglês:\n%s", output)
	}
	if readTestFile(t, delegation.SettingsPath(fixture.home)) != saved {
		t.Error("repetição alterou as configurações")
	}
	// Uma mudança posterior também vale, como accept informa.
	fixture.define(t, "pipelines/later.json", readFlow("Chegou depois.", "analyst"))
	if status, list, stderr := fixture.run(t, fixture.root, nil, "pipeline", "list"); status != 0 || stderr != "" || !strings.Contains(list, "[workspace] Chegou depois.") {
		t.Errorf("mudança posterior: %d %q\n%s", status, stderr, list)
	}
}

func TestCLITriageAcceptRecordsNothing(t *testing.T) {
	fixture := newDelegationFixture(t)
	if output := fixture.mustRun(t, "triage", "accept"); !strings.Contains(output, "não tem fluxos nem papéis próprios") {
		t.Errorf("sem definições: %q", output)
	}
	if _, err := os.Stat(delegation.SettingsPath(fixture.home)); !os.IsNotExist(err) {
		t.Errorf("sem definições gravou: %v", err)
	}
	fixture.mustRun(t, "runtime", "set", "analyst", "codex")
	saved := readTestFile(t, delegation.SettingsPath(fixture.home))
	if _, output, _ := fixture.run(t, fixture.root, []string{"CERNE_LANG=en"}, "triage", "accept"); !strings.Contains(output, "has no flows or roles of its own") {
		t.Errorf("em inglês: %q", output)
	}
	// Coleção insegura: um arquivo comum no lugar do diretório.
	fixture.define(t, "pipelines/release.json", releaseFlow)
	fixture.define(t, "agents", "não é um diretório")
	status, stdout, stderr := fixture.run(t, fixture.root, nil, "triage", "accept")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "definition-invalid") || !strings.Contains(stderr, filepath.Join("knowledge", "agents")) {
		t.Errorf("coleção insegura: %d %q %q", status, stdout, stderr)
	}
	if readTestFile(t, delegation.SettingsPath(fixture.home)) != saved {
		t.Error("configurações alteradas sem aceite")
	}
}

func TestCLITriageStatusShowsAcceptance(t *testing.T) {
	fixture := newDelegationFixture(t)
	expect := func(state string) {
		t.Helper()
		if output := fixture.mustRun(t, "triage", "status"); !strings.Contains(output, "Fluxos e papéis próprios: "+state) {
			t.Errorf("estado sem %q:\n%s", state, output)
		}
	}
	if status, output, _ := fixture.run(t, t.TempDir(), nil, "triage", "status"); status != 0 || strings.Contains(output, "próprios") {
		t.Errorf("fora de um workspace: %d\n%s", status, output)
	}
	expect("nenhum\n")
	fixture.define(t, "agents/releaser.md", roleDefinition("Prepara versões."))
	expect("não aceitos; execute cerne triage accept\n")
	fixture.mustRun(t, "triage", "accept")
	expect("aceitos nesta máquina\n")
	if output := fixture.mustRun(t, "triage", "status"); !strings.Contains(output, "  releaser     este chat\n") {
		t.Errorf("papel aceito ausente:\n%s", output)
	}

	fixture.unsafeGlobal(t)
	if output := fixture.hook(t, fixture.root, "claude"); !strings.Contains(output, "definition-invalid") || !strings.Contains(output, "cerne triage status") {
		t.Errorf("hook: %q", output)
	}
	status, stdout, stderr := fixture.run(t, fixture.root, nil, "triage", "status")
	if status != 1 || strings.Count(stderr, "erro: ") != 1 || !strings.Contains(stderr, "definition-invalid") || !strings.Contains(stderr, filepath.Join(".cerne", "agents")) {
		t.Errorf("causa: %d %q", status, stderr)
	}
	for _, expected := range []string{"Chats:\n", "Workspace: example, triagem ligada\n", "aceitos nesta máquina\n"} {
		if !strings.Contains(stdout, expected) {
			t.Errorf("diagnóstico sem %q:\n%s", expected, stdout)
		}
	}
	if _, stdout, _ := fixture.run(t, fixture.root, []string{"CERNE_LANG=en"}, "triage", "status"); !strings.Contains(stdout, "Own flows and roles: accepted on this machine\n") {
		t.Errorf("em inglês:\n%s", stdout)
	}
}
