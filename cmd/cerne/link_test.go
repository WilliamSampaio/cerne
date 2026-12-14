package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/localization"
)

func TestCLILinkSuccessReplaceNoopAndReadOnly(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	parent := t.TempDir()
	root := initWorkspaceWithCLI(t, binary, parent, "example")
	newSource := filepath.Join(parent, "geo app Ω")
	if err := os.Mkdir(newSource, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, newSource, "init", "--quiet")
	before := snapshotTree(t, newSource)

	start := time.Now()
	status, stdout, stderr := executeCLI(t, binary, root, nil, "link", "../geo app Ω", "--replace")
	if time.Since(start) > 5*time.Second {
		t.Fatal("link excedeu 5 segundos")
	}
	expectedNewSource := filepath.ToSlash(filepath.Join("..", "..", "geo app Ω"))
	expected := "Projeto: example\nSource anterior: ../source\nNovo source: " + expectedNewSource + "\nManifesto atualizado.\n"
	if status != 0 || stdout != expected || stderr != "" {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q\nesperado = %q", status, stdout, stderr, expected)
	}
	if !strings.Contains(readFile(t, filepath.Join(root, "knowledge", "cerne.json")), `"path": "`+expectedNewSource+`"`) {
		t.Fatalf("manifesto não atualizado:\n%s", readFile(t, filepath.Join(root, "knowledge", "cerne.json")))
	}
	if after := snapshotTree(t, newSource); !reflect.DeepEqual(before, after) {
		t.Fatalf("link alterou source\nantes=%#v\ndepois=%#v", before, after)
	}

	status, stdout, stderr = executeCLI(t, binary, root, nil, "link", "../geo app Ω")
	expected = "Projeto: example\nSource atual: " + expectedNewSource + "\nNenhuma alteração necessária.\n"
	if status != 0 || stdout != expected || stderr != "" {
		t.Fatalf("no-op status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}

	status, stdout, stderr = executeCLI(t, binary, root, nil, "status")
	if status != 0 || stderr != "" || !containsPathAlias(stdout, newSource) {
		t.Fatalf("status após link externo = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	status, stdout, stderr = executeCLI(t, binary, root, nil, "doctor")
	if status != 0 || stderr != "" || !strings.HasSuffix(stdout, "Workspace saudável\n") {
		t.Fatalf("doctor após link externo = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
}

func TestCLILinkRefusesReplacementWithoutFlag(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	parent := t.TempDir()
	root := initWorkspaceWithCLI(t, binary, parent, "example")
	newSource := filepath.Join(parent, "new-source")
	if err := os.Mkdir(newSource, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, newSource, "init", "--quiet")
	beforeManifest := readFile(t, filepath.Join(root, "knowledge", "cerne.json"))
	beforeOld := snapshotTree(t, filepath.Join(root, "source"))
	beforeNew := snapshotTree(t, newSource)

	status, stdout, stderr := executeCLI(t, binary, root, nil, "link", "../new-source")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "outro source já está configurado") ||
		!strings.Contains(stderr, "--replace") || !strings.Contains(stderr, "correção:") {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	if readFile(t, filepath.Join(root, "knowledge", "cerne.json")) != beforeManifest ||
		!reflect.DeepEqual(beforeOld, snapshotTree(t, filepath.Join(root, "source"))) ||
		!reflect.DeepEqual(beforeNew, snapshotTree(t, newSource)) {
		t.Fatal("recusa sem --replace alterou arquivos")
	}
}

func TestCLILinkFailuresHelpUsageAndPreReportFailure(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)

	t.Run("help", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "link", "--help")
		if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne link <caminho>") ||
			!strings.Contains(stdout, "--replace") || !strings.Contains(stdout, "Status 0") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("invalid usage", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "link", "--replace")
		expected := "erro: argumento inválido\nuso: cerne link <caminho> [--as <nome>] [--replace]\n"
		if status != 2 || stdout != "" || stderr != expected {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("workspace not found", func(t *testing.T) {
		dir := t.TempDir()
		status, stdout, stderr := executeCLI(t, binary, dir, nil, "link", dir)
		if status != 1 || stdout != "" || !strings.Contains(stderr, "workspace Cerne não localizado") ||
			!containsPathAlias(stderr, dir) || !strings.Contains(stderr, "correção:") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("invalid git path", func(t *testing.T) {
		parent := t.TempDir()
		root := initWorkspaceWithCLI(t, binary, parent, "example")
		dir := filepath.Join(parent, "plain-dir")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		status, stdout, stderr := executeCLI(t, binary, root, nil, "link", "../plain-dir", "--replace")
		if status != 1 || stdout != "" || !strings.Contains(stderr, "repositório Git válido") ||
			!containsPathAlias(stderr, dir) {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("bare repository", func(t *testing.T) {
		parent := t.TempDir()
		root := initWorkspaceWithCLI(t, binary, parent, "example")
		bare := filepath.Join(parent, "bare.git")
		if output, err := exec.Command("git", "init", "--bare", "--quiet", bare).CombinedOutput(); err != nil {
			t.Fatalf("git init --bare: %v: %s", err, output)
		}
		status, stdout, stderr := executeCLI(t, binary, root, nil, "link", "../bare.git", "--replace")
		if status != 1 || stdout != "" || !strings.Contains(stderr, "bare") || !containsPathAlias(stderr, bare) {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})
}

func TestCLILinkPreReportFailure(t *testing.T) {
	original := currentDirectory
	currentDirectory = func() (string, error) { return "", errors.New("cwd indisponível") }
	t.Cleanup(func() { currentDirectory = original })

	var stdout, stderr strings.Builder
	status := runLink([]string{"."}, &stdout, &stderr, localizer{language: localization.Default})
	if status != 1 || stdout.String() != "" ||
		!strings.Contains(stderr.String(), "correction: run the command in an accessible directory") {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout.String(), stderr.String())
	}
}

func TestCLILinkRegistersAdditionalRepositories(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	parent := t.TempDir()
	root := initWorkspaceWithCLI(t, binary, parent, "example")
	manifestPath := filepath.Join(root, "knowledge", "cerne.json")

	newRepo := func(name string) string {
		path := filepath.Join(parent, name)
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		gitOutput(t, path, "init", "--quiet")
		return path
	}
	frontend := newRepo("frontend")
	newRepo("infra")
	before := snapshotTree(t, frontend)

	status, stdout, stderr := executeCLI(t, binary, root, nil, "link", "../frontend", "--as", "frontend")
	expectedPath := filepath.ToSlash(filepath.Join("..", "..", "frontend"))
	expected := "Projeto: example\nRepositório frontend: " + expectedPath + "\nManifesto atualizado.\n"
	if status != 0 || stdout != expected || stderr != "" {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q\nesperado = %q", status, stdout, stderr, expected)
	}
	if after := snapshotTree(t, frontend); !reflect.DeepEqual(before, after) {
		t.Fatalf("registro alterou o repositório vinculado\nantes=%#v\ndepois=%#v", before, after)
	}

	if status, _, stderr = executeCLI(t, binary, root, nil, "link", "../infra", "--as", "infra"); status != 0 || stderr != "" {
		t.Fatalf("segundo registro status = %d stderr = %q", status, stderr)
	}

	manifest := readFile(t, manifestPath)
	frontendAt := strings.Index(manifest, `"frontend"`)
	infraAt := strings.Index(manifest, `"infra"`)
	if frontendAt < 0 || infraAt < 0 || frontendAt > infraAt {
		t.Fatalf("ordem de inserção não preservada:\n%s", manifest)
	}
	if !strings.Contains(manifest, `"source"`) {
		t.Fatalf("campo source perdido:\n%s", manifest)
	}

	t.Run("noop", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, root, nil, "link", "../frontend", "--as", "frontend")
		expected := "Projeto: example\nRepositório frontend: " + expectedPath + "\nNenhuma alteração necessária.\n"
		if status != 0 || stdout != expected || stderr != "" {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("replace preserva posicao e informa caminho anterior", func(t *testing.T) {
		outro := newRepo("frontend-v2")
		status, stdout, stderr := executeCLI(t, binary, root, nil, "link", "../frontend-v2", "--as", "frontend", "--replace")
		novo := filepath.ToSlash(filepath.Join("..", "..", "frontend-v2"))
		expected := "Projeto: example\nCaminho anterior: " + expectedPath + "\nRepositório frontend: " + novo + "\nManifesto atualizado.\n"
		if status != 0 || stdout != expected || stderr != "" {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q\nesperado = %q", status, stdout, stderr, expected)
		}
		manifest := readFile(t, manifestPath)
		if strings.Index(manifest, `"frontend"`) > strings.Index(manifest, `"infra"`) {
			t.Fatalf("replace moveu a entrada:\n%s", manifest)
		}
		_ = outro
	})

	t.Run("caminho relativo a partir de subdiretorio", func(t *testing.T) {
		docs := newRepo("docs")
		start := filepath.Join(root, "knowledge", "product")
		status, _, stderr := executeCLI(t, binary, start, nil, "link", filepath.Join("..", "..", "..", "docs"), "--as", "docs")
		if status != 0 || stderr != "" {
			t.Fatalf("status = %d stderr = %q", status, stderr)
		}
		_ = docs
	})

	t.Run("manifesto preservado em falha", func(t *testing.T) {
		before := readFile(t, manifestPath)
		for _, args := range [][]string{
			{"link", "../infra", "--as", "frontend"},
			{"link", "../infra", "--as", "source"},
			{"link", "../infra", "--as", "nome inválido"},
			{"link", "../nao-existe", "--as", "x"},
			{"link", "knowledge", "--as", "k"},
		} {
			status, stdout, stderr := executeCLI(t, binary, root, nil, args...)
			if status != 1 || stdout != "" || !strings.HasPrefix(stderr, "erro: ") {
				t.Fatalf("%v: status = %d stdout = %q stderr = %q", args, status, stdout, stderr)
			}
		}
		if readFile(t, manifestPath) != before {
			t.Fatal("manifesto alterado por falha bloqueante")
		}
	})

	t.Run("uso invalido", func(t *testing.T) {
		before := readFile(t, manifestPath)
		for _, args := range [][]string{
			{"link", "--as", "orfao"},
			{"link", "../infra", "--as"},
			{"link", "../infra", "--as", "a", "--as", "b"},
			{"link", "../infra", "--as", "a", "extra"},
			{"link", "../infra", "--desconhecida"},
		} {
			status, stdout, stderr := executeCLI(t, binary, root, nil, args...)
			if status != 2 || stdout != "" || !strings.Contains(stderr, "uso: cerne link") {
				t.Fatalf("%v: status = %d stdout = %q stderr = %q", args, status, stdout, stderr)
			}
		}
		if readFile(t, manifestPath) != before {
			t.Fatal("manifesto alterado por uso inválido")
		}
	})
}

func TestCLIUnlinkRemovesRegistrationOnly(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	parent := t.TempDir()
	root := initWorkspaceWithCLI(t, binary, parent, "example")
	manifestPath := filepath.Join(root, "knowledge", "cerne.json")
	for _, name := range []string{"frontend", "infra"} {
		path := filepath.Join(parent, name)
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		gitOutput(t, path, "init", "--quiet")
		if status, _, stderr := executeCLI(t, binary, root, nil, "link", "../"+name, "--as", name); status != 0 {
			t.Fatalf("registro de %s: %d %q", name, status, stderr)
		}
	}
	before := snapshotTree(t, filepath.Join(parent, "infra"))

	status, stdout, stderr := executeCLI(t, binary, root, nil, "unlink", "infra")
	expected := "Projeto: example\nRepositório removido: infra (" +
		filepath.ToSlash(filepath.Join("..", "..", "infra")) + ")\nManifesto atualizado.\n"
	if status != 0 || stdout != expected || stderr != "" {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q\nesperado = %q", status, stdout, stderr, expected)
	}
	if after := snapshotTree(t, filepath.Join(parent, "infra")); !reflect.DeepEqual(before, after) {
		t.Fatalf("unlink alterou o repositório vinculado\nantes=%#v\ndepois=%#v", before, after)
	}
	manifest := readFile(t, manifestPath)
	if strings.Contains(manifest, `"infra"`) || !strings.Contains(manifest, `"frontend"`) {
		t.Fatalf("manifesto = %s", manifest)
	}

	t.Run("falhas nao alteram o manifesto", func(t *testing.T) {
		before := readFile(t, manifestPath)
		for _, args := range [][]string{
			{"unlink", "infra"},
			{"unlink", "source"},
			{"unlink", "knowledge"},
		} {
			status, stdout, stderr := executeCLI(t, binary, root, nil, args...)
			if status != 1 || stdout != "" || !strings.HasPrefix(stderr, "erro: ") || !strings.Contains(stderr, "correção:") {
				t.Fatalf("%v: status = %d stdout = %q stderr = %q", args, status, stdout, stderr)
			}
		}
		for _, args := range [][]string{{"unlink"}, {"unlink", "a", "b"}, {"unlink", "--x"}} {
			status, stdout, stderr := executeCLI(t, binary, root, nil, args...)
			if status != 2 || stdout != "" || !strings.Contains(stderr, "uso: cerne unlink") {
				t.Fatalf("%v: status = %d stdout = %q stderr = %q", args, status, stdout, stderr)
			}
		}
		if readFile(t, manifestPath) != before {
			t.Fatal("manifesto alterado por falha")
		}
	})

	t.Run("remove vinculo quebrado", func(t *testing.T) {
		if err := os.Rename(filepath.Join(parent, "frontend"), filepath.Join(parent, "frontend-movido")); err != nil {
			t.Fatal(err)
		}
		if status, _, stderr := executeCLI(t, binary, root, nil, "unlink", "frontend"); status != 0 || stderr != "" {
			t.Fatalf("status = %d stderr = %q", status, stderr)
		}
		if strings.Contains(readFile(t, manifestPath), `"frontend"`) {
			t.Fatalf("registro mantido:\n%s", readFile(t, manifestPath))
		}
	})

	t.Run("ajuda", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "unlink", "--help")
		if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne unlink <nome>") || !strings.Contains(stdout, "Status 0") {
			t.Fatalf("status = %d stdout = %q stderr = %q", status, stdout, stderr)
		}
	})
}

// TestCLILinkRepositoryGitRefusals cobre os cenários negativos que exigem fixtures Git reais:
// repositório bare, diretório sem repositório Git e worktree de um repositório já registrado.
func TestCLILinkRepositoryGitRefusals(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	parent := t.TempDir()
	root := initWorkspaceWithCLI(t, binary, parent, "example")
	manifestPath := filepath.Join(root, "knowledge", "cerne.json")

	frontend := filepath.Join(parent, "frontend")
	if err := os.Mkdir(frontend, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, frontend, "init", "--quiet")
	gitOutput(t, frontend, "config", "user.email", "test@example.com")
	gitOutput(t, frontend, "config", "user.name", "Test")
	gitOutput(t, frontend, "commit", "--allow-empty", "-m", "init")
	if status, _, stderr := executeCLI(t, binary, root, nil, "link", "../frontend", "--as", "frontend"); status != 0 {
		t.Fatalf("registro: status = %d stderr = %q", status, stderr)
	}

	bare := filepath.Join(parent, "bare.git")
	if output, err := exec.Command("git", "init", "--bare", "--quiet", bare).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v %s", err, output)
	}
	semGit := filepath.Join(parent, "sem-git")
	if err := os.Mkdir(semGit, 0o755); err != nil {
		t.Fatal(err)
	}
	// Worktree do repositório já registrado: histórico compartilhado, portanto não independente.
	compartilhado := filepath.Join(parent, "frontend-wt")
	gitOutput(t, frontend, "worktree", "add", "--detach", compartilhado)

	before := readFile(t, manifestPath)
	cases := map[string]string{
		"bare":                   "../bare.git",
		"sem repositorio git":    "../sem-git",
		"worktree compartilhado": "../frontend-wt",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			status, stdout, stderr := executeCLI(t, binary, root, nil, "link", input, "--as", "candidato")
			if status != 1 || stdout != "" || !strings.HasPrefix(stderr, "erro: ") || !strings.Contains(stderr, "correção:") {
				t.Fatalf("status = %d stdout = %q stderr = %q", status, stdout, stderr)
			}
			if readFile(t, manifestPath) != before {
				t.Fatal("manifesto alterado por recusa")
			}
		})
	}
}
