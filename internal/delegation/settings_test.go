package delegation

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeSettings(t *testing.T, home, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(home, ".cerne"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(SettingsPath(home), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsAbsentAndUpdatePreservesOtherEntries(t *testing.T) {
	home := t.TempDir()
	if settings, err := LoadSettings(home); err != nil || settings.Version != 1 {
		t.Fatalf("ausente = %#v, %v", settings, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".cerne")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("leitura criou ~/.cerne")
	}
	root := t.TempDir()
	if err := UpdateSettings(home, func(settings *Settings) error {
		settings.Installations = map[string]Installation{"codex": {Version: 1, Command: "x"}}
		return settings.Bind("", "analyst", Binding{Runtime: "codex"})
	}); err != nil {
		t.Fatal(err)
	}
	off := false
	if err := UpdateSettings(home, func(settings *Settings) error {
		settings.ChangeWorkspace(root, func(workspace *WorkspaceSettings) { workspace.Triage = &off })
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	settings, err := LoadSettings(home)
	if err != nil || settings.Installations["codex"].Command != "x" || settings.Bindings["analyst"].Runtime != "codex" || settings.TriageEnabled(root) || !settings.TriageEnabled(t.TempDir()) {
		t.Fatalf("settings = %#v, %v", settings, err)
	}
	before, _ := os.ReadFile(SettingsPath(home))
	if UpdateSettings(home, func(settings *Settings) error { settings.Bindings = nil; return errors.New("x") }) == nil {
		t.Fatal("erro foi ignorado")
	}
	if after, _ := os.ReadFile(SettingsPath(home)); string(after) != string(before) {
		t.Fatal("falha alterou o arquivo")
	}
}

func TestSettingsRefuseInvalidContent(t *testing.T) {
	for name, content := range map[string]string{
		"json":      "{",
		"versão":    `{"version":2}`,
		"campo":     `{"version":1,"extra":true}`,
		"ligação":   `{"version":1,"bindings":{"analyst":{"runtime":"--x"}}}`,
		"comando":   `{"version":1,"runtimes":{"x":{"command":[]}}}`,
		"workspace": `{"version":1,"workspaces":{"relative":{}}}`,
		"tempo":     `{"version":1,"workspaces":{"/w":{"timeout_minutes":999}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			writeSettings(t, home, content)
			_, err := LoadSettings(home)
			var failure Failure
			if !errors.As(err, &failure) || failure.Code != "settings-invalid" {
				t.Fatalf("erro = %v", err)
			}
			if UpdateSettings(home, func(*Settings) error { return nil }) == nil {
				t.Fatal("arquivo inválido foi sobrescrito")
			}
		})
	}
}

func TestSettingsSymlinksAndWorkspaceIdentity(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink sem privilégio é coberto no CI Unix")
	}
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".cerne"), 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, SettingsPath(home)); err != nil {
		t.Fatal(err)
	}
	_, err := LoadSettings(home)
	expectFailure(t, err, "settings-unsafe", "", "")

	root, link := t.TempDir(), filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	settings := Settings{Version: 1}
	if err := settings.Bind(link, "analyst", Binding{Runtime: "codex"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := settings.Resolve(root, "analyst"); !ok || len(settings.Workspaces) != 1 {
		t.Fatalf("workspaces = %#v", settings.Workspaces)
	}
}
