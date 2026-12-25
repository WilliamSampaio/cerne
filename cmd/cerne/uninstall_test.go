package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/localization"
	"github.com/WilliamSampaio/cerne-cli/internal/skillinstall"
)

type uninstallFixture struct {
	home, binary, root, settings string
	environment                  []string
}

func newUninstallFixture(t *testing.T) uninstallFixture {
	t.Helper()
	base := canonicalCLIPath(t, t.TempDir())
	f := uninstallFixture{home: filepath.Join(base, "home"), binary: canonicalCLIPath(t, buildCLI(t))}
	if err := os.Mkdir(f.home, 0o755); err != nil {
		t.Fatal(err)
	}
	f.root = initWorkspaceWithCLI(t, f.binary, base, "example")
	f.settings = filepath.Join(f.home, ".claude", "settings.json")
	writeTestFile(t, f.settings, "{\n  \"theme\": \"dark\"\n}\n")
	writeTestFile(t, filepath.Join(f.home, ".claude", "skills", "mine", "SKILL.md"), "mine")
	f.environment = replaceEnvironment(skillHomeEnvironment(f.home), "PATH", filepath.Dir(f.binary)+string(os.PathListSeparator)+os.Getenv("PATH"))
	f.environment = replaceEnvironment(f.environment, "CERNE_LANG", "en")
	for _, args := range [][]string{{"triage", "install", "claude"}, {"triage", "install", "codex"}, {"skill", "install", "claude", "--global"}, {"skill", "install", "antigravity", "--global"}} {
		f.run(t, 0, args...)
	}
	return f
}

func (f uninstallFixture) run(t *testing.T, want int, args ...string) string {
	t.Helper()
	status, out, diagnostic := executeCLI(t, f.binary, f.root, f.environment, args...)
	if status != want {
		t.Fatalf("%v = %d, want %d: %q %q", args, status, want, out, diagnostic)
	}
	return out + diagnostic
}

func uninstallMissing(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	return os.IsNotExist(err)
}

func TestUninstallRemovesOnlyWhatCerneCreated(t *testing.T) {
	f := newUninstallFixture(t)
	project := snapshotTree(t, f.root)
	home := snapshotTree(t, f.home)
	if text := f.run(t, 0, "uninstall", "--dry-run"); !strings.Contains(text, "Nothing changed") || !strings.Contains(text, "cerne-context") || !strings.Contains(text, f.binary) {
		t.Fatal(text)
	}
	if text := f.run(t, 1, "uninstall"); !strings.Contains(text, "--dry-run") {
		t.Fatal(text)
	}
	f.run(t, 2, "uninstall", "--yes", "--dry-run")
	f.run(t, 2, "uninstall", "now")
	if !reflect.DeepEqual(home, snapshotTree(t, f.home)) {
		t.Fatal("refusals changed files")
	}

	text := f.run(t, 0, "self-destruct", "--yes")
	if data := readTestFile(t, f.settings); data != "{\n  \"theme\": \"dark\"\n}\n" {
		t.Fatalf("settings = %q", data)
	}
	for _, path := range []string{filepath.Join(f.home, ".cerne"), filepath.Join(f.home, ".codex", "hooks.json"), filepath.Join(f.home, ".codex", "rules", "cerne.rules")} {
		if !uninstallMissing(t, path) {
			t.Errorf("%s was kept", path)
		}
	}
	if left := skillinstall.MachineInstalled(f.home); len(left) != 0 {
		t.Errorf("skills left: %+v", left)
	}
	if uninstallMissing(t, filepath.Join(f.home, ".claude", "skills", "mine", "SKILL.md")) {
		t.Error("the person's skill was removed")
	}
	if uninstallMissing(t, f.binary) != (runtime.GOOS != "windows") {
		t.Errorf("binary: %s", text)
	}
	if !reflect.DeepEqual(project, snapshotTree(t, f.root)) {
		t.Error("the project changed")
	}
}

func TestUninstallKeepsOwnDefinitionsAndChangedSkills(t *testing.T) {
	f := newUninstallFixture(t)
	own := filepath.Join(f.home, ".cerne", "agents", "mine.md")
	stray := filepath.Join(f.home, ".cerne", "notes.txt")
	edited := filepath.Join(f.home, ".claude", "skills", skillinstall.SkillName, "SKILL.md")
	f.run(t, 0, "skill", "install", "codex", "cerne-context", "--global")
	older := filepath.Join(f.home, ".codex", "skills", skillinstall.SkillName, ".cerne-install.json")
	for path, content := range map[string]string{own: "mine", stray: "mine", edited: "mine"} {
		writeTestFile(t, path, content)
	}
	marker := readTestFile(t, older)
	at := strings.Index(marker, `"version": "`) + len(`"version": "`)
	writeTestFile(t, older, marker[:at]+"0.1.0"+marker[at+strings.Index(marker[at:], `"`):])
	f.run(t, 0, "uninstall", "--yes")
	for _, path := range []string{own, stray, edited, older} {
		if uninstallMissing(t, path) {
			t.Errorf("%s was removed", path)
		}
	}
	if !uninstallMissing(t, filepath.Join(f.home, ".cerne", "delegation.json")) || !uninstallMissing(t, filepath.Join(f.home, ".cerne", "audit")) {
		t.Error("settings were kept")
	}
}

func TestUninstallRefusesChangedHookAndDelegatedStage(t *testing.T) {
	f := newUninstallFixture(t)
	nested := f
	nested.environment = append(append([]string{}, f.environment...), "CERNE_DELEGATION=1")
	nested.run(t, 1, "uninstall", "--yes")
	writeTestFile(t, f.settings, strings.Replace(readTestFile(t, f.settings), `"timeout": 5`, `"timeout": 6`, 1))
	before := snapshotTree(t, f.home)
	f.run(t, 1, "uninstall", "--yes")
	if uninstallMissing(t, f.binary) || !reflect.DeepEqual(before, snapshotTree(t, f.home)) {
		t.Fatal("a failure changed files")
	}
}

func TestUninstallAsksBeforeRemoving(t *testing.T) {
	f := newUninstallFixture(t)
	own := filepath.Join(f.home, ".cerne", "agents", "mine.md")
	writeTestFile(t, own, "mine")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("PATH", filepath.Dir(f.binary))
	input, inputTerminal, terminal, executable := setupInput, setupInputIsTerminal, setupIsTerminal, uninstallExecutable
	defer func() {
		setupInput, setupInputIsTerminal, setupIsTerminal, uninstallExecutable = input, inputTerminal, terminal, executable
	}()
	setupInputIsTerminal = func() bool { return true }
	setupIsTerminal = func(io.Writer) bool { return true }
	uninstallExecutable = func() (string, error) { return f.binary, nil }
	before := snapshotTree(t, f.home)
	for _, test := range []struct {
		answers string
		removed bool
	}{{"\n\n", false}, {"y\n\n", false}, {"y\n\x03", false}, {"", false}, {"y\ny\n", true}} {
		reader := strings.NewReader(test.answers)
		setupInput = func() io.Reader { return reader }
		var out, diagnostic bytes.Buffer
		if code := runUninstall(nil, &out, &diagnostic, localizer{language: localization.English}, f.home); code != 0 || diagnostic.Len() != 0 {
			t.Fatalf("%q = %d %q %q", test.answers, code, out.String(), diagnostic.String())
		}
		if uninstallMissing(t, own) != test.removed || uninstallMissing(t, filepath.Join(f.home, ".cerne")) != test.removed {
			t.Fatalf("%q: %s", test.answers, out.String())
		}
		if !test.removed && (uninstallMissing(t, f.binary) || !reflect.DeepEqual(before, snapshotTree(t, f.home))) {
			t.Fatalf("%q changed files", test.answers)
		}
	}
}

func TestUninstallBinaryLeavesLinksAndWindowsForThePerson(t *testing.T) {
	binary := canonicalCLIPath(t, buildCLI(t))
	previous := uninstallExecutable
	defer func() { uninstallExecutable = previous }()
	uninstallExecutable = func() (string, error) { return binary, nil }
	t.Setenv("PATH", filepath.Dir(binary))
	if remove, manual, _ := uninstallBinary("windows"); remove != "" || manual != binary {
		t.Fatalf("windows = %q %q", remove, manual)
	}
	if remove, manual, _ := uninstallBinary("linux"); remove != binary || manual != "" {
		t.Fatalf("linux = %q %q", remove, manual)
	}
	link := filepath.Join(t.TempDir(), filepath.Base(binary))
	if err := os.Symlink(binary, link); err != nil {
		t.Skip(err)
	}
	t.Setenv("PATH", filepath.Dir(link))
	if remove, manual, _ := uninstallBinary("linux"); remove != "" || manual != link {
		t.Fatalf("link = %q %q", remove, manual)
	}
}

func TestUninstallPlansAgentSessionsAndRevokesConnection(t *testing.T) {
	home := t.TempDir()
	store := openai.NewStore(home)
	if err := store.Save(openai.Credential{ClientID: "fake-client", Subject: "fake-subject", RefreshToken: "fake-refresh"}); err != nil {
		t.Fatal(err)
	}
	log, err := session.Create(filepath.Join(store.Root, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append("session_started", 0, map[string]any{"cwd": t.TempDir(), "model": "fake-model"}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	var revocations int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		revocations++
		if r.FormValue("token") != "fake-refresh" {
			t.Errorf("revoke token mismatch")
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	oldDiscover, oldExecutable := agentDiscover, uninstallExecutable
	defer func() { agentDiscover, uninstallExecutable = oldDiscover, oldExecutable }()
	agentDiscover = func(context.Context, string, *http.Client) (openai.Discovery, error) {
		return openai.Discovery{RevocationEndpoint: server.URL}, nil
	}
	uninstallExecutable = func() (string, error) { return "", errors.New("test binary stays") }
	var stdout, stderr bytes.Buffer
	if code := runUninstall([]string{"--dry-run"}, &stdout, &stderr, localizer{language: localization.English}, home); code != 0 || !strings.Contains(stdout.String(), "Agent sessions: 1") || !strings.Contains(stdout.String(), filepath.Join(store.Root, "credentials")) {
		t.Fatalf("dry run code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if revocations != 0 {
		t.Fatal("dry run revoked")
	}
	if _, err := store.Load("fake-client"); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runUninstall([]string{"--yes"}, &stdout, &stderr, localizer{language: localization.English}, home); code != 0 || revocations != 1 {
		t.Fatalf("uninstall code=%d revocations=%d stderr=%s", code, revocations, stderr.String())
	}
	if _, err := os.Stat(store.Root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("agent data remains: %v", err)
	}
}

func TestUninstallKeepsThePersonsAgentRolesTeamsAndFlows(t *testing.T) {
	home := t.TempDir()
	store := openai.NewStore(home)
	if err := store.Save(openai.Credential{ClientID: "fake-client", Subject: "fake-subject"}); err != nil {
		t.Fatal(err)
	}
	role := filepath.Join(store.Root, "roles", "mine.md")
	if err := os.MkdirAll(filepath.Dir(role), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(role, []byte("---\ndescription: mine\n---\nbody\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Root, "credentials", "openai", "broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldExecutable := uninstallExecutable
	defer func() { uninstallExecutable = oldExecutable }()
	uninstallExecutable = func() (string, error) { return "", errors.New("test binary stays") }
	var stdout, stderr bytes.Buffer
	if code := runUninstall([]string{"--yes"}, &stdout, &stderr, localizer{language: localization.English}, home); code != 0 {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(role); err != nil {
		t.Fatalf("own role removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.Root, "credentials")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("credentials remain: %v", err)
	}
}
