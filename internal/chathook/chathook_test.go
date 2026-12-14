package chathook

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func executablePath() string {
	if runtime.GOOS == "windows" {
		return `C:\Program Files\Cerne\cerne.exe`
	}
	return "/opt/my tools/cerne"
}

func settingsPath(chat, directory string) string {
	if chat == "codex" {
		return filepath.Join(directory, "hooks.json")
	}
	return filepath.Join(directory, "settings.json")
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func install(t *testing.T, chat, directory string, previous Added) Added {
	t.Helper()
	plan, err := Install(chat, directory, executablePath(), previous)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	return plan.Added
}

const existing = `{
  "theme": "dark",
  "hooks": {
    "UserPromptSubmit": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "a && b > c"
          }
        ]
      }
    ],
    "Stop": []
  },
  "permissions": {
    "deny": [
      "Read(.env)"
    ],
    "allow": [
      "Bash(ls)"
    ]
  },
  "big": 12345678901234567890
}
`

func TestInstallIsIdempotentAndUninstallRestoresTheFile(t *testing.T) {
	for _, chat := range Chats {
		t.Run(chat, func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "with space")
			path := settingsPath(chat, directory)
			write(t, path, existing)
			added := install(t, chat, directory, Added{})
			content := read(t, path)
			for _, expected := range []string{`"theme": "dark"`, "a && b > c", "12345678901234567890", hookMarker + chat, `"timeout": 5`, "Bash(ls)"} {
				if !strings.Contains(content, expected) {
					t.Errorf("sem %q em %s", expected, content)
				}
			}
			if strings.Contains(content, "Bash(cerne delegate write *)") != (chat == "claude") {
				t.Errorf("permissões inesperadas: %s", content)
			}
			plan, err := Install(chat, directory, executablePath(), added)
			if err != nil || len(plan.Files) != 0 {
				t.Fatalf("repetição = %#v, %v", plan, err)
			}
			if !slices.Equal(plan.Added.Permissions, added.Permissions) {
				t.Fatalf("permissões esquecidas na repetição: %v", plan.Added.Permissions)
			}
			removal, err := Uninstall(chat, directory, added)
			if err != nil {
				t.Fatal(err)
			}
			if err := removal.Apply(); err != nil {
				t.Fatal(err)
			}
			if got := read(t, path); got != existing {
				t.Fatalf("remoção diferiu do original:\n%s", got)
			}
			if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode().Perm() != 0o640 {
				t.Fatalf("modo = %v", info.Mode())
			}
			if _, err := os.Stat(filepath.Join(directory, "rules", "cerne.rules")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("regras permaneceram: %v", err)
			}
		})
	}
}

func TestInstallCreatesAndRemovesAbsentFiles(t *testing.T) {
	for _, chat := range Chats {
		directory := filepath.Join(t.TempDir(), "absent")
		added := install(t, chat, directory, Added{})
		plan, err := Uninstall(chat, directory, added)
		if err != nil {
			t.Fatal(err)
		}
		if err := plan.Apply(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(settingsPath(chat, directory)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: arquivo permaneceu: %v", chat, err)
		}
	}
}

func TestUserOwnedPermissionIsKept(t *testing.T) {
	directory := t.TempDir()
	write(t, settingsPath("claude", directory), `{"permissions":{"allow":["Bash(cerne delegate read *)"]}}`)
	added := install(t, "claude", directory, Added{})
	plan, err := Uninstall("claude", directory, added)
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	if content := read(t, settingsPath("claude", directory)); !strings.Contains(content, "cerne delegate read") || strings.Contains(content, "cerne pipeline") {
		t.Fatalf("permissões = %s", content)
	}
}

func TestEditedOrUnsafeConfigurationIsRefusedWithoutChanges(t *testing.T) {
	for _, chat := range Chats {
		for name, content := range map[string]string{
			"json":    "{",
			"lista":   "[]",
			"hooks":   `{"hooks":[]}`,
			"evento":  `{"hooks":{"UserPromptSubmit":{}}}`,
			"repete":  `{"a":1,"a":2}`,
			"comment": "// x\n{}",
		} {
			directory := t.TempDir()
			path := settingsPath(chat, directory)
			write(t, path, content)
			if _, err := Install(chat, directory, executablePath(), Added{}); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s/%s: %v", chat, name, err)
			}
			if read(t, path) != content {
				t.Errorf("%s/%s: arquivo alterado", chat, name)
			}
		}

		directory := t.TempDir()
		added := install(t, chat, directory, Added{})
		path := settingsPath(chat, directory)
		edited := strings.Replace(read(t, path), `"timeout": 5`, `"timeout": 50`, 1)
		write(t, path, edited)
		if _, err := Uninstall(chat, directory, added); !errors.Is(err, ErrModified) {
			t.Errorf("%s: edição aceita na remoção: %v", chat, err)
		}
		if _, err := Install(chat, directory, executablePath(), added); !errors.Is(err, ErrModified) {
			t.Errorf("%s: edição aceita na ativação: %v", chat, err)
		}

		if runtime.GOOS != "windows" {
			directory := t.TempDir()
			target := filepath.Join(t.TempDir(), "target")
			write(t, target, "{}")
			if err := os.Symlink(target, settingsPath(chat, directory)); err != nil {
				t.Fatal(err)
			}
			if _, err := Install(chat, directory, executablePath(), Added{}); !errors.Is(err, ErrUnsafe) {
				t.Errorf("%s: link simbólico aceito: %v", chat, err)
			}
		}
	}
	directory := t.TempDir()
	write(t, filepath.Join(directory, "rules", "cerne.rules"), "# mine")
	if _, err := Install("codex", directory, executablePath(), Added{}); !errors.Is(err, ErrModified) {
		t.Errorf("regras alheias sobrescritas: %v", err)
	}
}

func TestFailedSecondFileRestoresTheFirst(t *testing.T) {
	directory := t.TempDir()
	path := settingsPath("codex", directory)
	write(t, path, existing)
	plan, err := Install("codex", directory, executablePath(), Added{})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(directory, "rules"), "não é diretório")
	if err := plan.Apply(); !errors.Is(err, ErrWrite) {
		t.Fatalf("erro = %v", err)
	}
	if read(t, path) != existing {
		t.Fatal("primeiro arquivo não foi restaurado")
	}

	directory = t.TempDir()
	if plan, err = Install("codex", directory, executablePath(), Added{}); err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	plan.Revert()
	if _, err := os.Stat(settingsPath("codex", directory)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Revert = %v", err)
	}
}

func TestConcurrentEditIsNotOverwritten(t *testing.T) {
	directory := t.TempDir()
	plan, err := Install("claude", directory, executablePath(), Added{})
	if err != nil {
		t.Fatal(err)
	}
	write(t, settingsPath("claude", directory), `{"theme":"light"}`)
	if err := plan.Apply(); !errors.Is(err, ErrWrite) || read(t, settingsPath("claude", directory)) != `{"theme":"light"}` {
		t.Fatalf("erro = %v", err)
	}
}

func TestHookCommandAndDirectory(t *testing.T) {
	command, err := hookCommand("codex", executablePath())
	if err != nil || !strings.HasPrefix(command, `"`) || !strings.HasSuffix(command, `cerne" triage hook --runtime codex`) && !strings.HasSuffix(command, `cerne.exe" triage hook --runtime codex`) || strings.Contains(command, `\`) {
		t.Fatalf("comando = %s, %v", command, err)
	}
	for _, path := range []string{"cerne", executablePath() + "$(x)", executablePath() + `"`} {
		if _, err := hookCommand("codex", path); !errors.Is(err, ErrCommand) {
			t.Errorf("%s: %v", path, err)
		}
	}
	home, custom := t.TempDir(), t.TempDir()
	for chat, variable := range map[string]string{"claude": "CLAUDE_CONFIG_DIR", "codex": "CODEX_HOME"} {
		none := func(string) (string, bool) { return "", false }
		if got := Directory(chat, home, none); got != filepath.Join(home, "."+chat) {
			t.Errorf("%s: %s", chat, got)
		}
		if got := Directory(chat, home, func(name string) (string, bool) { return custom, name == variable }); got != custom {
			t.Errorf("%s: %s", chat, got)
		}
	}
}
