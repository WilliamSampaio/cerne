package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/localization"
)

func TestHomeScreen(t *testing.T) {
	base := t.TempDir()
	root := initWorkspaceWithCLI(t, buildCLI(t), base, "example")
	home := filepath.Join(base, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	directory, lookup, terminal := currentDirectory, setupLookPath, setupIsTerminal
	defer func() { currentDirectory, setupLookPath, setupIsTerminal = directory, lookup, terminal }()
	tools := map[string]string{"cerne": cliBinary, "codex": fakeAgentBinary}
	setupLookPath = func(name string) (string, error) {
		if path, ok := tools[name]; ok {
			return path, nil
		}
		return "", errors.New("missing")
	}
	setupIsTerminal = func(io.Writer) bool { return true }
	show := func(current string, language localization.Language) string {
		t.Helper()
		before := snapshotTree(t, base)
		currentDirectory = func() (string, error) { return current, nil }
		var out, diagnostic bytes.Buffer
		if code := runLocalized(nil, &out, &diagnostic, localizer{language: language}, home); code != 0 || diagnostic.Len() != 0 {
			t.Fatalf("home = %d %q %q", code, out.String(), diagnostic.String())
		}
		if !reflect.DeepEqual(before, snapshotTree(t, base)) {
			t.Fatal("the home screen changed files")
		}
		if strings.Count(out.String(), "›") != 1 {
			t.Fatalf("want a single next step: %q", out.String())
		}
		return out.String()
	}
	if text := show(base, localization.PortugueseBrazil); !strings.Contains(text, "› cerne setup") || !strings.Contains(text, "conhecimento do projeto") {
		t.Fatal(text)
	}
	if text := show(root, localization.English); !strings.Contains(text, "› cerne setup") || !strings.Contains(text, "example") || !strings.Contains(text, "not connected") {
		t.Fatal(text)
	}
	environment := replaceEnvironment(skillHomeEnvironment(home), "PATH", filepath.Dir(cliBinary)+string(os.PathListSeparator)+os.Getenv("PATH"))
	if code, out, diagnostic := executeCLI(t, cliBinary, root, environment, "triage", "install", "codex"); code != 0 {
		t.Fatalf("%d %q %q", code, out, diagnostic)
	}
	if text := show(root, localization.English); !strings.Contains(text, "› codex") {
		t.Fatal(text)
	}

	setupIsTerminal = func(io.Writer) bool { return false }
	var out, diagnostic bytes.Buffer
	if code := runLocalized(nil, &out, &diagnostic, localizer{language: localization.English}, home); code != 2 || out.Len() != 0 || !strings.HasPrefix(diagnostic.String(), "error: provide a command\n") {
		t.Fatalf("redirected = %d %q %q", code, out.String(), diagnostic.String())
	}
}

func TestInitSuggestsSetupOnlyInTerminal(t *testing.T) {
	buildCLI(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("NO_COLOR", "1")
	for _, terminal := range []bool{true, false} {
		base := t.TempDir()
		previous := currentDirectory
		currentDirectory = func() (string, error) { return base, nil }
		file := withTerminal(t, terminal)
		code := runLocalized([]string{"init", "example"}, file, io.Discard, localizer{language: localization.English}, os.Getenv("HOME"))
		currentDirectory = previous
		data, _ := os.ReadFile(file.Name())
		if code != 0 || strings.Contains(string(data), "cerne setup") != terminal {
			t.Fatalf("terminal=%v: %d %q", terminal, code, data)
		}
	}
}

func TestSuggestionsFollowSymbolicLinks(t *testing.T) {
	real := canonicalCLIPath(t, t.TempDir())
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	if command := openChatCommand(real, link, "codex"); command != "codex" {
		t.Fatalf("command = %q", command)
	}
	buildCLI(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("NO_COLOR", "1")
	previous := currentDirectory
	defer func() { currentDirectory = previous }()
	currentDirectory = func() (string, error) { return link, nil }
	file := withTerminal(t, true)
	code := runLocalized([]string{"init", "example"}, file, io.Discard, localizer{language: localization.English}, home)
	if data, _ := os.ReadFile(file.Name()); code != 0 || !strings.Contains(string(data), "cerne setup") {
		t.Fatalf("init = %d %q", code, data)
	}
}
