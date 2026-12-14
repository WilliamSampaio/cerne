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
	declaredSourceURL   = "https://example.invalid/shop/api.git"
	declaredFrontendURL = "git@example.invalid:shop/web.git"
)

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
		"cerne.json": `{"name":"shop","version":2,"repositories":[` +
			`{"name":"source","path":"../shop/api","primary":true,"origin":"` + declaredSourceURL + `"},` +
			`{"name":"frontend","path":"../shop/web","origin":"` + declaredFrontendURL + `"},` +
			`{"name":"docs","path":"../docs"}]}`,
		"product/.gitkeep": "", "specs/.gitkeep": "", "decisions/.gitkeep": "",
		"policies/.gitkeep": "", "runs/.gitkeep": "",
	})
	locations := map[string]string{
		declaredSourceURL:   createRestoreGitRepository(t, map[string]string{"README.md": "api\n"}),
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

func TestRestoreDeclaredShowsPlanAndAcceptsConfirmation(t *testing.T) {
	for _, answer := range []string{"s\n", "SIM\n", "y\n", " Yes \n"} {
		t.Run(strings.TrimSpace(answer), func(t *testing.T) {
			fixture := newDeclaredRestore(t, answer, true)
			status, stdout, stderr := fixture.run()
			plan := "Repositórios declarados em shop:\n" +
				"  source    " + declaredSourceURL + "  -> shop/shop/api\n" +
				"  frontend  " + declaredFrontendURL + "      -> shop/shop/web\n" +
				"Clonar estes repositórios? [s/N] "
			if status != 0 || stderr != plan {
				t.Fatalf("status = %d\nstdout = %q\nstderr = %q\nplano = %q", status, stdout, stderr, plan)
			}
			if !strings.Contains(stdout, "Repositório clonado: frontend (") ||
				!strings.Contains(stdout, "Repositório não obtido: docs (../docs)\n") ||
				!strings.Contains(stdout, "cerne link <caminho> --as docs --replace") || strings.Contains(stdout, "example.invalid") {
				t.Fatalf("stdout = %q", stdout)
			}
			// O Git no Windows pode converter o fim de linha no checkout.
			if strings.TrimSpace(readFile(t, filepath.Join(fixture.parent, "shop", "shop", "web", "README.md"))) != "web" {
				t.Fatal("frontend não restaurado")
			}
		})
	}
}

func TestRestoreDeclaredRefusalRollsBack(t *testing.T) {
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

func TestRestoreDeclaredRequiresAuthorizationWithoutTerminal(t *testing.T) {
	fixture := newDeclaredRestore(t, "s\n", false)
	status, stdout, stderr := fixture.run()
	if status != 2 || stdout != "" || !strings.Contains(stderr, "--use-declared-origins") || len(fixture.cloned) != 0 {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(fixture.home, ".cerne")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("uso inválido criou audit: %v", err)
	}
}

func TestRestoreInvalidOriginStatusDependsOnWhereItWasGiven(t *testing.T) {
	const invalid = "http://example.invalid/shop/api.git"
	fixture := newDeclaredRestore(t, "", false)
	if status, _, stderr := fixture.run("--clone", invalid); status != 2 || !strings.Contains(stderr, "uso: ") {
		t.Fatalf("argumento: status = %d\nstderr = %q", status, stderr)
	}
	fixture.knowledge = createRestoreGitRepository(t, map[string]string{
		"cerne.json": `{"name":"shop","version":2,"repositories":[` +
			`{"name":"source","path":"../shop/api","primary":true,"origin":"` + invalid + `"}]}`,
		"product/.gitkeep": "", "specs/.gitkeep": "", "decisions/.gitkeep": "",
		"policies/.gitkeep": "", "runs/.gitkeep": "",
	})
	status, _, stderr := fixture.run("--use-declared-origins")
	if status != 1 || !strings.Contains(stderr, "origem declarada não é permitida") || len(fixture.cloned) != 0 {
		t.Fatalf("manifesto: status = %d\nstderr = %q\nclones = %v", status, stderr, fixture.cloned)
	}
}

func TestRestoreDeclaredFlagSkipsPrompt(t *testing.T) {
	fixture := newDeclaredRestore(t, "", false)
	restoreInput = failingReader{t}
	status, _, stderr := fixture.run("--use-declared-origins")
	if status != 0 || strings.Contains(stderr, "[s/N]") || !strings.Contains(stderr, declaredFrontendURL) || len(fixture.cloned) != 2 {
		t.Fatalf("status = %d\nstderr = %q\nclones = %v", status, stderr, fixture.cloned)
	}
}

func TestRestoreExplicitSourceUsesDeclaredOriginsOnlyWithFlag(t *testing.T) {
	for _, option := range []string{"--clone", "--source"} {
		t.Run(option, func(t *testing.T) {
			source := createRestoreGitRepository(t, map[string]string{"README.md": "explicit\n"})
			fixture := newDeclaredRestore(t, "", false)
			status, stdout, stderr := fixture.run(option, source)
			if status != 0 || stderr != "" || len(fixture.cloned) != 0 || !strings.Contains(stdout, "Repositório não obtido: frontend (") {
				t.Fatalf("status = %d\nstdout = %q\nstderr = %q\nclones = %v", status, stdout, stderr, fixture.cloned)
			}

			fixture = newDeclaredRestore(t, "", false)
			status, stdout, stderr = fixture.run(option, source, "--use-declared-origins")
			if status != 0 || strings.Contains(stderr, declaredSourceURL) || !strings.Contains(stderr, declaredFrontendURL) ||
				len(fixture.cloned) != 1 || !strings.Contains(stdout, "Repositório clonado: frontend (") {
				t.Fatalf("status = %d\nstdout = %q\nstderr = %q\nclones = %v", status, stdout, stderr, fixture.cloned)
			}
		})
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
