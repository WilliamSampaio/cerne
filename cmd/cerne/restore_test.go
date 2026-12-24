package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/localization"
)

const (
	declaredAPIURL      = "https://example.invalid/shop/api.git"
	declaredFrontendURL = "git@example.invalid:shop/web.git"
)

func TestParseRestoreArgs(t *testing.T) {
	for _, test := range []struct {
		args          []string
		ok, preauthed bool
		removed       string
	}{
		{[]string{"knowledge"}, true, false, ""},
		{[]string{"knowledge", "--use-declared-origins"}, true, true, ""},
		{[]string{"knowledge", "--clone", "source"}, true, false, "--clone"},
		{[]string{"knowledge", "--source", "../source", "--use-declared-origins"}, true, true, "--source"},
		{[]string{"knowledge", "--use-declared-origins", "--use-declared-origins"}, false, false, ""},
		{[]string{"knowledge", "extra"}, false, false, ""},
		{[]string{"--use-declared-origins", "knowledge"}, false, false, ""},
		{nil, false, false, ""},
	} {
		parsed, ok := parseRestoreArgs(test.args)
		if ok != test.ok || ok && (parsed.UseDeclaredOrigins != test.preauthed || parsed.RemovedFlag != test.removed) {
			t.Fatalf("parseRestoreArgs(%v) = %#v, %v", test.args, parsed, ok)
		}
	}
}

func TestCLIRestoreHelpAndInvalidUsage(t *testing.T) {
	binary := buildCLI(t)
	for language, required := range map[string][]string{
		"pt-BR": {"cerne restore <origem-knowledge> [--use-declared-origins]", "~/.cerne/audit", "cerne link"},
		"en":    {"cerne restore <knowledge-origin> [--use-declared-origins]", "~/.cerne/audit", "cerne link"},
	} {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "--lang", language, "restore", "--help")
		if status != 0 || stderr != "" || strings.Contains(stdout, "--clone") || strings.Contains(stdout, "--source") {
			t.Fatalf("%s: status=%d stdout=%q stderr=%q", language, status, stdout, stderr)
		}
		for _, text := range required {
			if !strings.Contains(stdout, text) {
				t.Errorf("%s: ajuda sem %q", language, text)
			}
		}
	}
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "restore", "knowledge", "extra")
	expected := "erro: argumento inválido\nuso: cerne restore <origem-knowledge> [--use-declared-origins]\n"
	if status != 2 || stdout != "" || stderr != expected {
		t.Fatalf("uso: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func TestCLIRestoreRemovedFlags(t *testing.T) {
	binary := buildCLI(t)
	home := t.TempDir()
	for _, flag := range []string{"--clone", "--source"} {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), skillHomeEnvironment(home), "--lang", "en", "restore", "https://host/k.git", flag, "x")
		if status != 2 || stdout != "" || !strings.Contains(stderr, flag+" was removed from cerne restore") || !strings.Contains(stderr, "cerne link <folder>") {
			t.Fatalf("%s: status=%d stdout=%q stderr=%q", flag, status, stdout, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".cerne")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("flag removida criou audit: %v", err)
	}
}

func TestCLIRestoreRejectsInvalidOriginBeforeAudit(t *testing.T) {
	binary := buildCLI(t)
	home := t.TempDir()
	secret := "https://user:password@example.invalid/knowledge.git"
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), skillHomeEnvironment(home), "restore", secret, "--use-declared-origins")
	if status != 2 || stdout != "" || strings.Contains(stderr, "password") {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".cerne")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("uso inválido criou audit: %v", err)
	}
}

type declaredRestore struct {
	parent, home, knowledge string
	cloned                  []string
}

// newDeclaredRestore prepara knowledge com três repositórios e substitui o clone por uma tabela de
// origens locais, para exercitar a CLI sem rede.
func newDeclaredRestore(t *testing.T, answer string, terminal bool) *declaredRestore {
	t.Helper()
	fixture := &declaredRestore{parent: t.TempDir(), home: t.TempDir()}
	fixture.knowledge = createRestoreGitRepository(t, map[string]string{
		"cerne.json": `{"name":"shop","version":3,"repositories":[` +
			`{"name":"api","origin":"` + declaredAPIURL + `"},` +
			`{"name":"frontend","origin":"` + declaredFrontendURL + `"},` +
			`{"name":"docs"}]}`,
		"product/.gitkeep": "", "specs/.gitkeep": "", "decisions/.gitkeep": "",
		"policies/.gitkeep": "", "runs/.gitkeep": "",
	})
	locations := map[string]string{
		declaredAPIURL:      createRestoreGitRepository(t, map[string]string{"README.md": "api\n"}),
		declaredFrontendURL: createRestoreGitRepository(t, map[string]string{"README.md": "web\n"}),
	}
	previousInput, previousTerminal, previousClone := restoreInput, restoreInputTerminal, findRestoreClone
	t.Cleanup(func() {
		restoreInput, restoreInputTerminal, findRestoreClone = previousInput, previousTerminal, previousClone
	})
	restoreInput = strings.NewReader(answer)
	restoreInputTerminal = func() bool { return terminal }
	findRestoreClone = func() (func(string, string) error, error) {
		clone, err := gitexec.FindClone()
		return func(origin, destination string) error {
			if location, ok := locations[origin]; ok {
				fixture.cloned = append(fixture.cloned, origin)
				origin = location
			}
			return clone(origin, destination)
		}, err
	}
	t.Setenv("HOME", fixture.home)
	t.Setenv("USERPROFILE", fixture.home)
	t.Chdir(fixture.parent)
	return fixture
}

func (fixture *declaredRestore) run(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	status := runRestore(append([]string{fixture.knowledge}, args...), &stdout, &stderr, localizer{language: localization.PortugueseBrazil})
	return status, stdout.String(), stderr.String()
}

func TestRestoreShowsPlanAndAcceptsConfirmation(t *testing.T) {
	for _, answer := range []string{"s\n", "SIM\n", "y\n", " Yes \n"} {
		t.Run(strings.TrimSpace(answer), func(t *testing.T) {
			fixture := newDeclaredRestore(t, answer, true)
			status, stdout, stderr := fixture.run()
			if status != 0 || !strings.HasPrefix(stderr, "Repositórios declarados em shop:\n") || !strings.HasSuffix(stderr, "Clonar estes repositórios? [s/N] ") ||
				!strings.Contains(stderr, "-> shop/api") || !strings.Contains(stderr, "-> shop/frontend") || strings.Contains(stderr, "docs") {
				t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
			}
			if !strings.Contains(stdout, "Repositório clonado: frontend (") || !strings.Contains(stdout, "Repositório não obtido: docs\n") ||
				!strings.Contains(stdout, "cerne link <pasta>") || strings.Contains(stdout, "example.invalid") {
				t.Fatalf("stdout = %q", stdout)
			}
			if strings.TrimSpace(readFile(t, filepath.Join(fixture.parent, "shop", "frontend", "README.md"))) != "web" {
				t.Fatal("frontend não restaurado")
			}
			if _, err := os.Stat(filepath.Join(fixture.parent, "shop", "source")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("restore criou source: %v", err)
			}
		})
	}
}

func TestRestoreRefusalRollsBack(t *testing.T) {
	// Uma resposta sem quebra de linha veio de uma entrada encerrada e não vale como confirmação.
	for name, answer := range map[string]string{"empty": "\n", "eof": "", "no": "n\n", "other": "sure\n", "truncated": "s"} {
		t.Run(name, func(t *testing.T) {
			fixture := newDeclaredRestore(t, answer, true)
			status, stdout, stderr := fixture.run()
			if status != 1 || stdout != "" || !strings.Contains(stderr, "restauração não autorizada") || len(fixture.cloned) != 0 {
				t.Fatalf("status = %d\nstdout = %q\nstderr = %q\nclones = %v", status, stdout, stderr, fixture.cloned)
			}
			if entries, err := os.ReadDir(fixture.parent); err != nil || len(entries) != 0 {
				t.Fatalf("recusa deixou arquivos: %v, %v", entries, err)
			}
			if len(auditEntries(t, fixture.home)) != 1 {
				t.Fatal("recusa sem auditoria")
			}
		})
	}
}

func TestRestoreRequiresAuthorizationWithoutTerminal(t *testing.T) {
	fixture := newDeclaredRestore(t, "s\n", false)
	status, stdout, stderr := fixture.run()
	if status != 2 || stdout != "" || !strings.Contains(stderr, "--use-declared-origins") || len(fixture.cloned) != 0 {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(fixture.home, ".cerne")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("uso inválido criou audit: %v", err)
	}
}

func TestRestoreInvalidDeclaredOriginIsOperational(t *testing.T) {
	fixture := newDeclaredRestore(t, "", false)
	fixture.knowledge = createRestoreGitRepository(t, map[string]string{
		"cerne.json":       `{"name":"shop","version":3,"repositories":[{"name":"api","origin":"http://example.invalid/shop/api.git"}]}`,
		"product/.gitkeep": "", "specs/.gitkeep": "", "decisions/.gitkeep": "",
		"policies/.gitkeep": "", "runs/.gitkeep": "",
	})
	status, _, stderr := fixture.run("--use-declared-origins")
	if status != 1 || !strings.Contains(stderr, "origem declarada não permitida") || len(fixture.cloned) != 0 || strings.Contains(stderr, "example.invalid") {
		t.Fatalf("status = %d\nstderr = %q\nclones = %v", status, stderr, fixture.cloned)
	}
}

func TestRestoreFlagSkipsPrompt(t *testing.T) {
	fixture := newDeclaredRestore(t, "", false)
	restoreInput = failingReader{t}
	status, _, stderr := fixture.run("--use-declared-origins")
	if status != 0 || strings.Contains(stderr, "[s/N]") || !strings.Contains(stderr, declaredFrontendURL) || len(fixture.cloned) != 2 {
		t.Fatalf("status = %d\nstderr = %q\nclones = %v", status, stderr, fixture.cloned)
	}
	audit := readFile(t, filepath.Join(fixture.home, ".cerne", "audit", auditEntries(t, fixture.home)[0].Name()))
	if strings.Contains(audit, "example.invalid") || !strings.Contains(audit, `"status": "succeeded"`) {
		t.Fatalf("audit = %s", audit)
	}
}

func TestTerminalInputRejectsNullDevice(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if terminalInput(null) {
		t.Fatal("dispositivo nulo tratado como terminal")
	}
}

type failingReader struct{ t *testing.T }

func (reader failingReader) Read([]byte) (int, error) {
	reader.t.Error("a entrada não deveria ser lida")
	return 0, io.EOF
}
