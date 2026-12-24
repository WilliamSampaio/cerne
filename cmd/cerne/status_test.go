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
	"unicode/utf8"

	"github.com/WilliamSampaio/cerne-cli/internal/localization"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

func TestRenderStatusColorOnTTY(t *testing.T) {
	f := withTerminal(t, true)
	t.Setenv("NO_COLOR", "")

	longPath := "/tmp/example/" + strings.Repeat("very-long-directory-name/", 5) + "knowledge"
	report := workspace.WorkspaceReport{
		ProjectName: "example",
		Root:        "/tmp/example",
		Repositories: []workspace.RepositoryReport{
			{Name: "knowledge", Path: longPath, Branch: "main", Commit: "abc1234", State: workspace.RepositoryClean},
			{Name: "source", Path: "/tmp/example/source", Branch: "main", Commit: "def5678", State: workspace.RepositoryPending},
		},
	}
	renderStatus(f, report, "cerne context --json", localizer{language: localization.Default})

	content, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	output := string(content)
	for _, want := range []string{
		ansiGreen + "✓" + ansiReset,
		ansiYellow + "!" + ansiReset,
		ansiBold + "Knowledge" + ansiReset,
		ansiBold + "source" + ansiReset,
		ansiDim + "Path" + ansiReset,
		longPath, // FR-010: long paths are never truncated
	} {
		if !strings.Contains(output, want) {
			t.Errorf("output does not contain %q:\n%s", want, output)
		}
	}
}

func TestRenderStatusAlignmentAcrossLanguages(t *testing.T) {
	report := workspace.WorkspaceReport{
		ProjectName: "example",
		Root:        "/tmp/example",
		Repositories: []workspace.RepositoryReport{
			{Name: "knowledge", Path: "/tmp/example/knowledge", Branch: "main", Commit: "abc1234", State: workspace.RepositoryClean},
			{Name: "source", Path: "/tmp/example/source", Branch: "main", Commit: "def5678", State: workspace.RepositoryPending},
		},
	}

	for _, language := range []localization.Language{localization.English, localization.PortugueseBrazil} {
		t.Run(string(language), func(t *testing.T) {
			f := withTerminal(t, true)
			t.Setenv("NO_COLOR", "")
			renderStatus(f, report, "cerne context --json", localizer{language: language})

			content, err := os.ReadFile(f.Name())
			if err != nil {
				t.Fatalf("ReadFile() error = %v", err)
			}
			plain := ansiEscapeSequence.ReplaceAllString(string(content), "")

			var valueColumns []int
			for _, line := range strings.Split(plain, "\n") {
				field, indented := strings.CutPrefix(line, "  ")
				match := fieldLinePattern.FindStringSubmatch(field)
				if !indented || match == nil {
					continue // skip titles, blank lines, and non label/value lines
				}
				label, gap := match[1], match[2]
				valueColumns = append(valueColumns, utf8.RuneCountInString(label)+utf8.RuneCountInString(gap))
			}
			if len(valueColumns) != 6 {
				t.Fatalf("%s: no field lines found in:\n%s", language, plain)
			}
			for _, column := range valueColumns[1:] {
				if column != valueColumns[0] {
					t.Errorf("%s: value column not aligned to a single position across the output: %v", language, valueColumns)
				}
			}
		})
	}
}

func TestCLIStatusCleanWorkspace(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	root := initWorkspaceWithRepositoryCLI(t, binary, t.TempDir(), "example")
	knowledge := filepath.Join(root, "knowledge")
	source := filepath.Join(root, "source")
	gitOutput(t, knowledge, "config", "core.autocrlf", "false")
	gitOutput(t, knowledge, "config", "user.email", "test@example.com")
	gitOutput(t, knowledge, "config", "user.name", "Test")
	gitOutput(t, knowledge, "add", ".")
	gitOutput(t, knowledge, "commit", "-m", "init")
	gitOutput(t, source, "config", "core.autocrlf", "false")
	gitOutput(t, source, "config", "user.email", "test@example.com")
	gitOutput(t, source, "config", "user.name", "Test")
	gitOutput(t, source, "commit", "--allow-empty", "-m", "init")
	knowledgeBranch := gitOutput(t, knowledge, "symbolic-ref", "--short", "HEAD")
	sourceBranch := gitOutput(t, source, "symbolic-ref", "--short", "HEAD")
	knowledgeCommit := gitOutput(t, knowledge, "rev-parse", "--short=7", "HEAD")
	sourceCommit := gitOutput(t, source, "rev-parse", "--short=7", "HEAD")
	expected := expectedStatus(root, "example",
		repositoryExpectation{"Knowledge", knowledge, knowledgeBranch, knowledgeCommit, "✓ limpo", 0, 0, 0},
		repositoryExpectation{"source", source, sourceBranch, sourceCommit, "✓ limpo", 0, 0, 0},
	)

	status, stdout, stderr := executeCLI(t, binary, root, nil, "status")
	if status != 0 || stdout != expected || stderr != "" {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q\nesperado = %q", status, stdout, stderr, expected)
	}

	subdir := filepath.Join(source, "pkg")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	status, stdout, stderr = executeCLI(t, binary, subdir, nil, "status")
	if status != 0 || stdout != expected || stderr != "" {
		t.Fatalf("subdir status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
}

func TestCLIStatusPendingDetachedAndNoCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	root := initWorkspaceWithRepositoryCLI(t, binary, t.TempDir(), "example")
	source := filepath.Join(root, "source")
	gitOutput(t, source, "config", "core.autocrlf", "false")
	gitOutput(t, source, "config", "user.email", "test@example.com")
	gitOutput(t, source, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(source, "tracked.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, source, "add", "tracked.txt")
	gitOutput(t, source, "commit", "-m", "init")
	gitOutput(t, source, "checkout", "--detach")
	commit := gitOutput(t, source, "rev-parse", "--short=7", "HEAD")
	if err := os.WriteFile(filepath.Join(source, "tracked.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "staged.txt"), []byte("staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, source, "add", "staged.txt")
	if err := os.WriteFile(filepath.Join(source, "untracked.txt"), []byte("untracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	status, stdout, stderr := executeCLI(t, binary, root, nil, "status")
	if status != 0 || stderr != "" {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	for _, want := range []string{
		"Knowledge\n",
		"  Commit: sem commits\n",
		"source\n",
		"  Branch: detached HEAD\n",
		"  Commit: " + commit + "\n",
		"  Estado: ! alterações pendentes\n",
		"  Modificados: 1\n",
		"  Em stage: 1\n",
		"  Não rastreados: 1\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout não contém %q:\n%s", want, stdout)
		}
	}
}

func TestCLIStatusFailuresHelpUsageAndReadOnly(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)

	t.Run("help", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "status", "--help")
		if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne status") ||
			!strings.Contains(stdout, "Leitura exclusiva") || !strings.Contains(stdout, "detached HEAD") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("invalid usage", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "status", "extra")
		expected := "erro: argumento inválido\nuso: cerne status\n"
		if status != 2 || stdout != "" || stderr != expected {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("workspace not found", func(t *testing.T) {
		dir := t.TempDir()
		status, stdout, stderr := executeCLI(t, binary, dir, nil, "status")
		if status != 1 || stdout != "" || !strings.Contains(stderr, "workspace Cerne não localizado") ||
			!containsPathAlias(stderr, dir) || !strings.Contains(stderr, "correção:") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("missing manifest", func(t *testing.T) {
		root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
		manifest := filepath.Join(root, "knowledge", "cerne.json")
		if err := os.Remove(manifest); err != nil {
			t.Fatal(err)
		}
		status, stdout, stderr := executeCLI(t, binary, root, nil, "status")
		if status != 1 || stdout != "" || !strings.Contains(stderr, "manifesto Cerne ausente") ||
			!containsPathAlias(stderr, manifest) {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("knowledge is not a git repository", func(t *testing.T) {
		root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
		knowledge := filepath.Join(root, "knowledge")
		if err := os.RemoveAll(filepath.Join(knowledge, ".git")); err != nil {
			t.Fatal(err)
		}
		status, stdout, stderr := executeCLI(t, binary, root, nil, "status")
		if status != 1 || stdout != "" || !strings.Contains(stderr, "repositório Git") ||
			!containsPathAlias(stderr, knowledge) {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("read only", func(t *testing.T) {
		root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
		before := snapshotTree(t, root)
		status, stdout, stderr := executeCLI(t, binary, root, nil, "status")
		after := snapshotTree(t, root)
		if status != 0 || stdout == "" || stderr != "" {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("status alterou o workspace\nantes=%#v\ndepois=%#v", before, after)
		}
	})
}

func TestCLIStatusWarnsAboutOriginsWithoutWriting(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	root := initWorkspaceWithRepositoryCLI(t, binary, t.TempDir(), "example")
	source := filepath.Join(root, "source")
	gitOutput(t, source, "remote", "add", "origin", "https://example.invalid/org/app.git")
	manifest := filepath.Join(root, "knowledge", "cerne.json")
	before := readFile(t, manifest)
	status, stdout, stderr := executeCLI(t, binary, root, nil, "--lang", "en", "status")
	if status != 0 || stdout == "" || stderr != "warning: repository source: origin not recorded in the manifest\ncorrection: run cerne link "+displayPath(canonicalCLIPath(t, source))+"\n" {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	if readFile(t, manifest) != before {
		t.Fatal("status gravou o manifesto")
	}

	if status, _, stderr := executeCLI(t, binary, root, nil, "--lang", "en", "link", "source"); status != 0 || stderr != "" {
		t.Fatalf("link: %d %q", status, stderr)
	}
	gitOutput(t, source, "remote", "set-url", "origin", "https://example.invalid/org/app-v2.git")
	_, _, stderr = executeCLI(t, binary, root, nil, "--lang", "en", "status")
	if !strings.Contains(stderr, "recorded origin differs from the current remote") || strings.Contains(stderr, "example.invalid") {
		t.Fatalf("stderr = %q", stderr)
	}
	if status, _, stderr := executeCLI(t, binary, root, nil, "link", "source"); status != 0 || stderr != "" {
		t.Fatalf("relink: %d %q", status, stderr)
	}
	if !strings.Contains(readFile(t, manifest), "app-v2.git") {
		t.Fatalf("revincular não atualizou a origem:\n%s", readFile(t, manifest))
	}
	if _, _, stderr = executeCLI(t, binary, root, nil, "status"); stderr != "" {
		t.Fatalf("aviso após revincular: %q", stderr)
	}
}

func TestCLIStatusPreReportFailure(t *testing.T) {
	original := currentDirectory
	currentDirectory = func() (string, error) { return "", errors.New("cwd indisponível") }
	t.Cleanup(func() { currentDirectory = original })

	var stdout, stderr strings.Builder
	status := runStatus(nil, &stdout, &stderr, localizer{language: localization.Default})
	if status != 1 || stdout.String() != "" ||
		!strings.Contains(stderr.String(), "correction: run the command in an accessible directory") {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout.String(), stderr.String())
	}
}

type repositoryExpectation struct {
	Title     string
	Path      string
	Branch    string
	Commit    string
	State     string
	Modified  int
	Staged    int
	Untracked int
}

func expectedStatus(root, project string, repositories ...repositoryExpectation) string {
	var output strings.Builder
	output.WriteString("Projeto: " + project + "\n")
	output.WriteString("Workspace: " + displayPath(root) + "\n\n")
	for index, repository := range repositories {
		if index > 0 {
			output.WriteString("\n")
		}
		output.WriteString(repository.Title + "\n")
		output.WriteString("  Caminho: " + displayPath(repository.Path) + "\n")
		output.WriteString("  Branch: " + repository.Branch + "\n")
		output.WriteString("  Commit: " + repository.Commit + "\n")
		output.WriteString("  Estado: " + repository.State + "\n")
		output.WriteString("  Modificados: " + strconv.Itoa(repository.Modified) + "\n")
		output.WriteString("  Em stage: " + strconv.Itoa(repository.Staged) + "\n")
		output.WriteString("  Não rastreados: " + strconv.Itoa(repository.Untracked) + "\n")
	}
	output.WriteString("\nPróximo comando: cerne context --json\n")
	return output.String()
}

func TestCLIStatusNextCommand(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)

	t.Run("english without workflow", func(t *testing.T) {
		root := initWorkspaceWithCLI(t, binary, t.TempDir(), "example")
		environment := replaceEnvironment(portugueseTestEnvironment(), "CERNE_LANG", "en")
		status, stdout, stderr := executeCLI(t, binary, root, environment, "status")
		if status != 0 || stderr != "" || !strings.HasSuffix(stdout, "\n\nNext command: cerne context --json\n") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("pending workflow", func(t *testing.T) {
		gitDir := filepath.Dir(gitPath)
		if _, err := os.Stat(filepath.Join(gitDir, "specify")); err == nil {
			t.Skip("specify está no mesmo diretório do Git")
		}
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", gitDir)
		parent := t.TempDir()
		status, stdout, stderr := executeCLI(t, binary, parent, environment, "init", "example", "--workflow", "speckit")
		if status != 0 {
			t.Fatalf("init status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
		root := filepath.Join(parent, "example")
		status, stdout, stderr = executeCLI(t, binary, root, environment, "status")
		if status != 0 || stderr != "" || !strings.HasSuffix(stdout, "\n\nPróximo comando: cerne workflow setup\n") {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("help and failures have no next command", func(t *testing.T) {
		for _, args := range [][]string{{"status", "--help"}, {"status", "extra"}, {"status"}} {
			_, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, args...)
			if strings.Contains(stdout+stderr, "Próximo comando: cerne") {
				t.Fatalf("%v mostrou o próximo comando\nstdout = %q\nstderr = %q", args, stdout, stderr)
			}
		}
	})
}

const (
	workspaceNotFoundCorrectionPT = "correção: crie um workspace com cerne init <nome-do-projeto> ou restaure um com cerne restore <origem-knowledge>\n"
	workspaceNotFoundCorrectionEN = "correction: create a workspace with cerne init <project-name> or restore one with cerne restore <knowledge-origin>\n"
)

func TestCLIWorkspaceNotFoundCorrectionCitesCommands(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	other := t.TempDir()
	for _, language := range []struct{ code, correction string }{{"pt-BR", workspaceNotFoundCorrectionPT}, {"en", workspaceNotFoundCorrectionEN}} {
		environment := replaceEnvironment(portugueseTestEnvironment(), "CERNE_LANG", language.code)
		for _, args := range [][]string{{"status"}, {"link", other}, {"unlink", "extra"}, {"workflow", "setup"}} {
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), environment, args...)
			if status != 1 || stdout != "" || !strings.HasSuffix(stderr, language.correction) {
				t.Fatalf("%s %v: status = %d\nstdout = %q\nstderr = %q", language.code, args, status, stdout, stderr)
			}
		}
	}
}

func TestRenderStatusNextCommandStyles(t *testing.T) {
	report := workspace.WorkspaceReport{ProjectName: "example", Root: "/tmp/example"}

	t.Run("bold command on color terminal", func(t *testing.T) {
		f := withTerminal(t, true)
		t.Setenv("NO_COLOR", "")
		renderStatus(f, report, "cerne workflow setup", localizer{language: localization.PortugueseBrazil})
		content, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(string(content), "\n\n"+ansiCyan+"›"+ansiReset+" "+ansiBold+"cerne workflow setup"+ansiReset+"\n") {
			t.Fatalf("saída = %q", content)
		}
	})

	t.Run("plain with NO_COLOR on terminal", func(t *testing.T) {
		f := withTerminal(t, true)
		t.Setenv("NO_COLOR", "1")
		renderStatus(f, report, "cerne context --json", localizer{language: localization.English})
		content, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(string(content), "\n\n› cerne context --json\n") || strings.Contains(string(content), "\x1b[") {
			t.Fatalf("saída = %q", content)
		}
	})
}
