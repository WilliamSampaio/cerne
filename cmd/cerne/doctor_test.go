package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/localization"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

func TestCLIDoctorHealthyWarningAndInvalidReports(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)

	t.Run("healthy exact stdout", func(t *testing.T) {
		root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
		start := time.Now()
		status, stdout, stderr := executeCLI(t, binary, root, nil, "doctor")
		if time.Since(start) > 5*time.Second {
			t.Fatal("doctor excedeu 5 segundos")
		}
		if status != 0 || stdout != expectedDoctorHealthy || stderr != "" {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("warning name differs", func(t *testing.T) {
		root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
		if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"),
			[]byte(`{"name":"other","version":3,"repositories":[]}`+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		status, stdout, stderr := executeCLI(t, binary, root, nil, "doctor")
		if status != 0 || stderr != "" || !strings.Contains(stdout, "Workspace com avisos") ||
			!strings.Contains(stdout, "! Manifesto: name válido difere do nome da raiz; correção:") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("invalid report names the field and hides its value", func(t *testing.T) {
		root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
		if err := os.RemoveAll(filepath.Join(root, "knowledge", "product")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"),
			[]byte(`{"name":"example","version":3,"repositories":[],"secret":"nao-vazar"}`+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		status, stdout, stderr := executeCLI(t, binary, root, nil, "doctor")
		if status != 1 || stderr != "" || countReportLines(stdout) != 9 ||
			!strings.Contains(stdout, "Workspace inválido") || !strings.Contains(stdout, "✗ Manifesto (secret): campo recusado; correção:") ||
			strings.Contains(stdout, "nao-vazar") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("Git unavailable is diagnostic", func(t *testing.T) {
		root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
		env := replaceEnvironment(portugueseTestEnvironment(), "PATH", t.TempDir())
		status, stdout, stderr := executeCLI(t, binary, root, env, "doctor")
		if status != 1 || stderr != "" || countReportLines(stdout) != 9 ||
			!strings.Contains(stdout, "✗ Git: indisponível; correção: instale o Git") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})
}

func TestCLIDoctorHelpUsagePortablePathAndReadOnly(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)

	t.Run("help", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "doctor", "--help")
		if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne doctor") ||
			!strings.Contains(stdout, "Status 0") || !strings.Contains(stdout, "Leitura exclusiva") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("invalid usage", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "doctor", "extra")
		expected := "erro: argumento inválido\nuso: cerne doctor\n"
		if status != 2 || stdout != "" || stderr != expected {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("spaces unicode and read only", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "área com espaços")
		if err := os.Mkdir(parent, 0o755); err != nil {
			t.Fatal(err)
		}
		root := initWorkspaceWithCLI(t, binary, parent, "portable")
		before := snapshotTree(t, root)
		status, stdout, stderr := executeCLI(t, binary, root, nil, "doctor")
		after := snapshotTree(t, root)
		if status != 0 || stdout != expectedDoctorHealthy || stderr != "" {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("doctor alterou o workspace\nantes=%#v\ndepois=%#v", before, after)
		}
	})
}

func TestDoctorDirectoryChecksAreTranslatedToEnglish(t *testing.T) {
	populated := t.TempDir()
	for _, name := range []string{"knowledge", "source"} {
		if err := os.Mkdir(filepath.Join(populated, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(populated, "knowledge", "cerne.json"),
		[]byte(`{"name":"example","version":3,"repositories":[{"name":"source"}]}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name, root, want string
	}{
		{"found", populated, "found"},
		{"missing", t.TempDir(), "not found as a regular directory; correction: create or restore the expected directory"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout strings.Builder
			diagnosis := workspace.Doctor(test.root, nil, adaptAccess)
			renderDiagnosis(&stdout, diagnosis, localizer{language: localization.English})
			output := stdout.String()
			if !strings.Contains(output, "Knowledge repository: "+test.want+"\n") {
				t.Errorf("saída não contém %q: %q", test.want, output)
			}
			if test.name == "found" && !strings.Contains(output, "Repository (source): found\n") {
				t.Errorf("repositório sem tradução: %q", output)
			}
			if strings.Contains(output, "operational failure") {
				t.Errorf("check sem tradução em inglês: %q", output)
			}
		})
	}
}

func TestCLIDoctorReportsRepositoryProblems(t *testing.T) {
	binary := buildCLI(t)
	root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
	far := filepath.Join(t.TempDir(), "far")
	if err := os.Mkdir(far, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, far, "init", "--quiet")
	manifest := `{"name":"example","version":3,"repositories":[{"name":"far","path":` + strconv.Quote(filepath.ToSlash(far)) + `},{"name":"inside","path":"knowledge/x"}]}`
	if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"), []byte(manifest+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	status, stdout, stderr := executeCLI(t, binary, root, nil, "--lang", "en", "doctor")
	if status != 1 || stderr != "" || !strings.Contains(stdout, "! Repository (far): absolute path does not work on other machines") ||
		!strings.Contains(stdout, "✗ Repository (inside): path points inside the workspace") {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
}

func TestCLIDoctorPreReportFailure(t *testing.T) {
	original := currentDirectory
	currentDirectory = func() (string, error) { return "", errors.New("cwd indisponível") }
	t.Cleanup(func() { currentDirectory = original })

	var stdout, stderr strings.Builder
	status := runDoctor(nil, &stdout, &stderr, localizer{language: localization.Default})
	if status != 1 || stdout.String() != "" ||
		!strings.Contains(stderr.String(), "correction: run the command in an accessible directory") ||
		strings.Contains(stderr.String(), "Workspace ") {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout.String(), stderr.String())
	}
}

func TestRenderDiagnosisColorOnTTY(t *testing.T) {
	f := withTerminal(t, true)
	t.Setenv("NO_COLOR", "")

	diagnosis := workspace.Diagnosis{
		Status: workspace.Warnings,
		Checks: []workspace.CheckResult{
			{ID: "manifest", Label: "Manifest", Detail: "ok", Severity: workspace.Pass},
			{ID: "workflow", Label: "Workflow", Detail: "pending", Severity: workspace.Warning},
			{ID: "git-available", Label: "Git", Detail: "missing", Severity: workspace.Error},
		},
	}
	renderDiagnosis(f, diagnosis, localizer{language: localization.Default})

	content, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	output := string(content)
	for _, want := range []string{
		ansiGreen + "✓" + ansiReset,
		ansiYellow + "!" + ansiReset,
		ansiRed + "✗" + ansiReset,
		ansiBold + "Workspace check" + ansiReset,
		ansiDim + "Manifest" + ansiReset,
	} {
		if !strings.Contains(output, want) {
			t.Errorf("output does not contain %q:\n%s", want, output)
		}
	}
}

const expectedDoctorHealthy = `✓ Manifesto: legível
✓ Repositório de conhecimento: encontrado
✓ Independência Git: raízes e históricos distintos
✓ Isolamento de versionamento: nenhum repositório contém o outro
✓ Caminhos do manifesto: válidos
✓ Diretórios obrigatórios: product, specs, decisions, policies e runs encontrados
✓ Git: disponível
✓ Permissões: leitura e escrita confirmadas
✓ Versão do manifesto: versão 3 suportada
Workspace saudável
`
