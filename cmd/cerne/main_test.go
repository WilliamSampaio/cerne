package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
	"github.com/WilliamSampaio/cerne-cli/internal/localization"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

var testBinaryDir, cliBinary, fakeAgentBinary, workflowToolBinary string
var workflowToolBuild sync.Once
var workflowToolBuildError error
var workflowToolBuildOutput []byte

func TestMain(m *testing.M) {
	if os.Getenv("CERNE_RESUME_CHILD") == "1" {
		os.Exit(m.Run())
	}
	var err error
	testBinaryDir, err = os.MkdirTemp("", "cerne-cli-tests-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cliBinary = filepath.Join(testBinaryDir, executableFilename("cerne"))
	fakeAgentBinary = filepath.Join(testBinaryDir, executableFilename("codex"))
	for _, build := range []struct{ output, source string }{
		{cliBinary, "."},
		{fakeAgentBinary, "./testdata/fakeagent"},
	} {
		output, buildErr := exec.Command("go", "build", "-o", build.output, build.source).CombinedOutput()
		if buildErr != nil {
			fmt.Fprintf(os.Stderr, "go build %s: %v: %s\n", build.source, buildErr, output)
			_ = os.RemoveAll(testBinaryDir)
			os.Exit(1)
		}
	}
	agentContext = func(ctx context.Context, cwd, repo string) (wsctx.Result, error) {
		return wsctx.LoadExecutable(ctx, cliBinary, cwd, repo)
	}
	status := m.Run()
	if err := os.RemoveAll(testBinaryDir); err != nil {
		fmt.Fprintf(os.Stderr, "remove test binaries: %v\n", err)
		status = 1
	}
	os.Exit(status)
}

const expectedGlobalHelp = `Cerne administra workspaces com repositórios Git independentes de conhecimento e código-fonte.

Uso:
  cerne [--lang <en|pt-BR>] <comando> [argumentos]
  cerne --help
  cerne --version

Comandos:
  init        Cria um workspace Cerne
  restore     Restaura um workspace Cerne existente
  doctor      Valida a estrutura e a segurança do workspace
  status      Exibe o estado local dos repositórios
  link        Vincula um repositório Git local como source
  workflow    Inicializa o workflow declarado no workspace
  context     Exibe o contexto estrutural do workspace
  skill       Instala skills Cerne no perfil do agente
  triage      Tria mensagens do chat e delega o fluxo
  pipeline    Mostra os fluxos e papéis usados pela triagem
  runtime     Escolhe qual agente executa cada papel
  delegate    Executa um passo de um fluxo em outro agente
  config      Administra preferências do usuário
  completion  Gera script de completion de shell (bash, zsh)

Opções:
  --lang       Usa en ou pt-BR somente nesta execução
  --help       Exibe esta ajuda
  --version    Exibe a versão do Cerne

Idioma:
  CERNE_LANG seleciona temporariamente o idioma. A ordem é --lang, CERNE_LANG,
  preferência salva e pt-BR. Use "cerne config --help" para persistir a escolha.

Use "cerne <comando> --help" para detalhes de um comando.
`

func TestCLIGlobalHelpAndVersion(t *testing.T) {
	binary := buildCLI(t)
	for _, test := range []struct {
		argument string
		expected string
	}{
		{"--help", (localizer{language: localization.Default}).text(messageGlobalHelp)},
		{"--version", "cerne 0.14.0\n"},
	} {
		t.Run(test.argument, func(t *testing.T) {
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), skillHomeEnvironment(t.TempDir()), test.argument)
			if status != 0 || stdout != test.expected || stderr != "" {
				t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
			}
		})
	}
}

func TestCLIVersionCanBeOverriddenAtBuildTime(t *testing.T) {
	name := "cerne"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(t.TempDir(), name)
	command := exec.Command("go", "build", "-ldflags", "-X main.version=v9.8.7", "-o", binary, ".")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v: %s", err, output)
	}
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "--version")
	if status != 0 || stdout != "cerne v9.8.7\n" || stderr != "" {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
}

func TestCLIEnglishHelpForEveryCommand(t *testing.T) {
	binary := buildCLI(t)
	environment := skillHomeEnvironment(t.TempDir())
	commands := [][]string{
		{"--help"},
		{"init", "--help"},
		{"restore", "--help"},
		{"doctor", "--help"},
		{"status", "--help"},
		{"link", "--help"},
		{"unlink", "--help"},
		{"workflow", "--help"},
		{"context", "--help"},
		{"skill", "--help"},
		{"config", "--help"},
	}
	for _, args := range commands {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			arguments := append([]string{"--lang", "en"}, args...)
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), environment, arguments...)
			if status != 0 || stderr != "" || !strings.Contains(stdout, "Usage:") {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
			}
			for _, portuguese := range []string{"Uso:", "Saídas:", "Efeitos:", "Exemplo:", "correção:"} {
				if strings.Contains(stdout, portuguese) {
					t.Fatalf("help contém português %q: %q", portuguese, stdout)
				}
			}
		})
	}
}

func TestCLIRemovedCommandsExitWithUsageStatus(t *testing.T) {
	binary := buildCLI(t)
	for _, test := range []struct{ language, want string }{{"pt-BR", "foi removido"}, {"en", "was removed"}} {
		for _, args := range [][]string{{"origin", "set", "x"}, {"origin", "unset", "x"}, {"migrate"}, {"origin", "--help"}} {
			arguments := append([]string{"--lang", test.language}, args...)
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, arguments...)
			if status != 2 || stdout != "" || !strings.Contains(stderr, test.want) {
				t.Fatalf("%s %v: status=%d stdout=%q stderr=%q", test.language, args, status, stdout, stderr)
			}
		}
	}
}

func TestCLIEnglishReportsAndJSONInvariance(t *testing.T) {
	binary := buildCLI(t)
	parent := t.TempDir()
	home := t.TempDir()
	environment := skillHomeEnvironment(home)

	status, stdout, stderr := executeCLI(t, binary, parent, environment, "--lang", "en", "init", "example")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "Created workspace \"example\".") {
		t.Fatalf("init: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	root := filepath.Join(parent, "example")
	if err := os.Mkdir(filepath.Join(root, "source"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, filepath.Join(root, "source"), "init", "--quiet")

	for _, test := range []struct {
		args []string
		want string
	}{
		{args: []string{"doctor"}, want: "Healthy workspace\n"},
		{args: []string{"status"}, want: "Project: example\n"},
		{args: []string{"context"}, want: "Status: healthy\n"},
		{args: []string{"link", "source"}, want: "Manifest updated.\n"},
		{args: []string{"link", "source"}, want: "No changes required.\n"},
	} {
		arguments := append([]string{"--lang", "en"}, test.args...)
		status, stdout, stderr = executeCLI(t, binary, root, environment, arguments...)
		if status != 0 || stderr != "" || !strings.Contains(stdout, test.want) {
			t.Fatalf("%v: status=%d stdout=%q stderr=%q", test.args, status, stdout, stderr)
		}
		for _, portuguese := range []string{"Projeto:", "Caminho:", "Estado:", "saudável", "Nenhuma alteração"} {
			if strings.Contains(stdout, portuguese) {
				t.Fatalf("%v contém português %q: %q", test.args, portuguese, stdout)
			}
		}
	}

	statusEN, jsonEN, stderrEN := executeCLI(t, binary, root, environment, "--lang", "en", "context", "--json")
	statusPT, jsonPT, stderrPT := executeCLI(t, binary, root, environment, "--lang", "pt-BR", "context", "--json")
	if statusEN != statusPT || jsonEN != jsonPT || stderrEN != stderrPT {
		t.Fatalf("JSON varia por idioma:\nen=%d %q %q\npt=%d %q %q", statusEN, jsonEN, stderrEN, statusPT, jsonPT, stderrPT)
	}
}

func TestCLIEnglishFailuresAndNeutralVersion(t *testing.T) {
	binary := buildCLI(t)
	environment := skillHomeEnvironment(t.TempDir())
	for _, test := range []struct {
		args   []string
		status int
		want   string
	}{
		{args: []string{"unknown"}, status: 2, want: "error: unknown command\n"},
		{args: []string{"git", "inspect", "--runtime", "claude", "--task", "t1", "--json"}, status: 2, want: "error: unknown command\n"},
		{args: []string{"status", "extra"}, status: 2, want: "error: invalid argument\n"},
		{args: []string{"workflow", "setup"}, status: 1, want: "error: Cerne workspace not found"},
	} {
		arguments := append([]string{"--lang", "en"}, test.args...)
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), environment, arguments...)
		if status != test.status || stdout != "" || !strings.Contains(stderr, test.want) {
			t.Fatalf("%v: status=%d stdout=%q stderr=%q", test.args, status, stdout, stderr)
		}
		if strings.Contains(stderr, "erro:") || strings.Contains(stderr, "correção:") {
			t.Fatalf("%v contém português: %q", test.args, stderr)
		}
	}
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), environment, "--lang", "en", "--version")
	if status != 0 || stdout != "cerne 0.14.0\n" || stderr != "" {
		t.Fatalf("version: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func TestCLIRuntimeAndAgentAreMutuallyExclusive(t *testing.T) {
	binary := buildCLI(t)
	for _, args := range [][]string{
		{"init", "example", "--workflow", "speckit", "--runtime", "codex", "--agent", "codex"},
		{"workflow", "setup", "--runtime", "codex", "--agent", "codex"},
	} {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, args...)
		if status != 2 || stdout != "" || !strings.Contains(stderr, "uso:") {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", args, status, stdout, stderr)
		}
	}
}

func TestCLIAgentRejectsLogicalRoleValue(t *testing.T) {
	binary := buildCLI(t)
	for _, args := range [][]string{
		{"init", "example", "--workflow", "speckit", "--agent", "qa"},
		{"workflow", "setup", "--agent", "qa"},
	} {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, args...)
		if status != 2 || stdout != "" || !strings.Contains(stderr, "uso:") {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", args, status, stdout, stderr)
		}
	}
}

func TestCLIAgentIsNotARegisteredSubcommand(t *testing.T) {
	binary := buildCLI(t)
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "agent")
	if status != 2 || stdout != "" || !strings.Contains(stderr, "comando desconhecido") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

var (
	ansiEscapeSequence = regexp.MustCompile("\x1b\\[[0-9;]*m")
	fieldLinePattern   = regexp.MustCompile(`^(\S.*\S|\S)( {2,})(\S.*)$`)
)

func TestRenderDiagnosisAndStatusLayoutWithNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	t.Run("doctor", func(t *testing.T) {
		f := withTerminal(t, true)
		diagnosis := workspace.Diagnosis{
			Status: workspace.Warnings,
			Checks: []workspace.CheckResult{
				{ID: "manifest", Label: "Manifest", Detail: "ok", Severity: workspace.Pass},
				{ID: "workflow", Label: "Workflow", Detail: "pending", Severity: workspace.Warning},
			},
		}
		renderDiagnosis(f, diagnosis, localizer{language: localization.Default})

		content, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		output := string(content)
		if strings.ContainsRune(output, '\x1b') {
			t.Errorf("output contains ANSI sequence with NO_COLOR set:\n%s", output)
		}
		for _, want := range []string{"◆ Workspace check\n", "✓", "!"} {
			if !strings.Contains(output, want) {
				t.Errorf("output missing layout element %q with NO_COLOR set:\n%s", want, output)
			}
		}
	})

	t.Run("status", func(t *testing.T) {
		f := withTerminal(t, true)
		report := workspace.WorkspaceReport{
			ProjectName: "example",
			Root:        "/tmp/example",
			Repositories: []workspace.RepositoryReport{
				{Name: "knowledge", Path: "/tmp/example/knowledge", Branch: "main", Commit: "abc1234", State: workspace.RepositoryClean},
			},
		}
		renderStatus(f, report, "cerne context --json", localizer{language: localization.Default})

		content, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		output := string(content)
		if strings.ContainsRune(output, '\x1b') {
			t.Errorf("output contains ANSI sequence with NO_COLOR set:\n%s", output)
		}
		if !strings.Contains(output, "\nKnowledge\n") {
			t.Errorf("output missing section title with NO_COLOR set:\n%s", output)
		}
	})
}

func TestCLIDoctorAndStatusNoANSIOutsideTTY(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	root := initWorkspaceWithRepositoryCLI(t, binary, t.TempDir(), "example")

	for _, args := range [][]string{{"doctor"}, {"status"}} {
		status, stdout, stderr := executeCLI(t, binary, root, nil, args...)
		if status != 0 || stderr != "" {
			t.Fatalf("%v: status = %d\nstdout = %q\nstderr = %q", args, status, stdout, stderr)
		}
		if strings.ContainsRune(stdout, '\x1b') {
			t.Fatalf("%v: stdout contém sequência ANSI fora de TTY:\n%s", args, stdout)
		}
		if !strings.Contains(stdout, "✓") {
			t.Fatalf("%v: stdout deveria manter o ícone mesmo sem cor:\n%s", args, stdout)
		}
	}
}

func canonicalCLIPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(resolved)
}

func buildCLI(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), executableFilename("cerne"))
	installToolBinary(t, cliBinary, binary)
	return binary
}

func TestBuildCLIKeepsIndependentCopies(t *testing.T) {
	first, second := buildCLI(t), buildCLI(t)
	shared, err := os.Stat(cliBinary)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{first, second} {
		copyInfo, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if os.SameFile(shared, copyInfo) || (runtime.GOOS != "windows" && copyInfo.Mode()&0o111 == 0) {
			t.Fatalf("CLI copy is shared or not executable: %s", path)
		}
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	status, stdout, stderr := executeCLI(t, second, t.TempDir(), nil, "--version")
	if status != 0 || stdout != "cerne 0.14.0\n" || stderr != "" {
		t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
}

func initWorkspaceWithCLI(t *testing.T, binary, parent, name string) string {
	t.Helper()
	status, stdout, stderr := executeCLI(t, binary, parent, nil, "init", name)
	if status != 0 {
		t.Fatalf("init status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	return filepath.Join(parent, name)
}

// initWorkspaceWithRepositoryCLI cria o workspace e um repositório Git vazio em <raiz>/source,
// vinculado pelo link: o layout que o init criava antes do manifesto 3.
func initWorkspaceWithRepositoryCLI(t *testing.T, binary, parent, name string) string {
	t.Helper()
	root := initWorkspaceWithCLI(t, binary, parent, name)
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, source, "init", "--quiet")
	if status, stdout, stderr := executeCLI(t, binary, root, nil, "link", "source"); status != 0 {
		t.Fatalf("link status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
	}
	return root
}

func skillHomeEnvironment(home string) []string {
	environment := removeEnvironment(os.Environ(), "CERNE_LANG")
	environment = replaceEnvironment(environment, "HOME", home)
	return replaceEnvironment(environment, "USERPROFILE", home)
}

func portugueseTestEnvironment() []string {
	return replaceEnvironment(os.Environ(), "CERNE_LANG", string(localization.PortugueseBrazil))
}

func auditEntries(t *testing.T, home string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(home, ".cerne", "audit"))
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func assertNoGlobalSkills(t *testing.T, home string) {
	t.Helper()
	for _, path := range []string{
		filepath.Join(home, ".codex", "skills", "cerne-context"),
		filepath.Join(home, ".claude", "skills", "cerne-context"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("global skill destination exists: %s (%v)", path, err)
		}
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func countReportLines(stdout string) int {
	count := 0
	for _, line := range strings.Split(strings.TrimSuffix(stdout, "\n"), "\n") {
		if strings.HasPrefix(line, "✓ ") || strings.HasPrefix(line, "✗ ") || strings.HasPrefix(line, "! ") {
			count++
		}
	}
	return count
}

type snapshotEntry struct {
	Mode fs.FileMode
	Size int64
	Hash [32]byte
}

func snapshotTree(t *testing.T, root string) map[string]snapshotEntry {
	return snapshotTreeFiltered(t, root, false)
}

func snapshotTreeWithoutGit(t *testing.T, root string) map[string]snapshotEntry {
	return snapshotTreeFiltered(t, root, true)
}

func snapshotTreeFiltered(t *testing.T, root string, skipGit bool) map[string]snapshotEntry {
	t.Helper()
	out := map[string]snapshotEntry{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if skipGit && (relative == ".git" || strings.HasPrefix(relative, ".git"+string(filepath.Separator))) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		item := snapshotEntry{Mode: info.Mode()}
		if !info.IsDir() {
			item.Size = info.Size()
		}
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			item.Hash = sha256.Sum256(data)
		}
		out[relative] = item
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func buildWorkflowTools(t *testing.T, provider string, fail bool) string {
	t.Helper()
	directory := t.TempDir()
	program := `package main
import ("fmt"; "os"; "os/exec"; "path/filepath"; "strings")
func main() {
  executable, _ := os.Executable()
  name := strings.TrimSuffix(filepath.Base(executable), filepath.Ext(executable))
  if name == "git" {
    for _, argument := range os.Args[1:] {
      if argument == "clone" {
        if _, err := os.Stat(filepath.Join(filepath.Dir(executable), "fail")); err == nil {
          destination := os.Args[len(os.Args)-1]
          _ = os.WriteFile(filepath.Join(destination, "partial"), []byte("partial"), 0644)
          fmt.Fprintln(os.Stderr, "SECRET raw Git output")
          os.Exit(9)
        }
      }
    }
    if realGit := os.Getenv("CERNE_TEST_REAL_GIT"); realGit != "" {
      command := exec.Command(realGit, os.Args[1:]...)
      command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
      if err := command.Run(); err != nil { os.Exit(1) }
      return
    }
    if err := os.Mkdir(".git", 0755); err != nil { os.Exit(1) }
    return
  }
  root, marker := ".specify", ".specify/init-options.json"
  if name == "openspec" { root, marker = "openspec", "openspec/config.yaml" }
  if name == "specify" && len(os.Args) >= 4 && os.Args[1] == "integration" && os.Args[2] == "install" {
    agentRoot := map[string]string{"codex": ".agents/skills", "claude": ".claude/skills"}[os.Args[3]]
    if agentRoot == "" { os.Exit(2) }
    commands := []string{"speckit-analyze","speckit-checklist","speckit-clarify","speckit-constitution","speckit-converge","speckit-implement","speckit-plan","speckit-specify","speckit-tasks","speckit-taskstoissues"}
    for _, command := range commands {
      skill := filepath.Join(agentRoot, command, "SKILL.md")
      if err := os.MkdirAll(filepath.Dir(skill), 0755); err != nil { os.Exit(1) }
      content := "---\nname: \""+command+"\"\ndescription: \"Run the "+command+" workflow.\"\n---\n\n# "+command+"\n"
      if err := os.WriteFile(skill, []byte(content), 0644); err != nil { os.Exit(1) }
    }
    record := strings.Join(os.Args[1:], "\n") + "\n" + strings.Join(os.Environ(), "\n")
    if err := os.WriteFile(filepath.Join(agentRoot, "record"), []byte(record), 0644); err != nil { os.Exit(1) }
    return
  }
  if _, err := os.Stat(filepath.Join(filepath.Dir(executable), "fail")); err == nil {
    _ = os.MkdirAll(root, 0755); fmt.Fprintln(os.Stderr, "SECRET raw provider output"); os.Exit(9)
  }
  if err := os.MkdirAll(filepath.Dir(marker), 0755); err != nil { os.Exit(1) }
  if name == "openspec" { _ = os.MkdirAll(filepath.Join(root, "specs"), 0755) }
  if err := os.WriteFile(marker, []byte("configured"), 0644); err != nil { os.Exit(1) }
  record := strings.Join(os.Args[1:], "\n") + "\n" + strings.Join(os.Environ(), "\n")
  if err := os.WriteFile(filepath.Join(root, "record"), []byte(record), 0644); err != nil { os.Exit(1) }
}`
	workflowToolBuild.Do(func() {
		workflowToolBinary = filepath.Join(testBinaryDir, executableFilename("workflow-test-tool"))
		workflowSource := filepath.Join(testBinaryDir, "workflow-test-tool.go")
		if workflowToolBuildError = os.WriteFile(workflowSource, []byte(program), 0o644); workflowToolBuildError != nil {
			return
		}
		workflowToolBuildOutput, workflowToolBuildError = exec.Command("go", "build", "-o", workflowToolBinary, workflowSource).CombinedOutput()
	})
	if workflowToolBuildError != nil {
		t.Fatalf("build workflow tool: %v: %s", workflowToolBuildError, workflowToolBuildOutput)
	}
	tool := filepath.Join(directory, executableFilename("workflow-test-tool"))
	installToolBinary(t, workflowToolBinary, tool)
	installToolBinary(t, tool, filepath.Join(directory, executableFilename("git")))
	if provider != "" {
		installWorkflowTool(t, directory, provider)
	}
	if fail {
		if err := os.WriteFile(filepath.Join(directory, "fail"), []byte("1"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func installWorkflowTool(t *testing.T, directory, provider string) {
	t.Helper()
	name := map[string]string{"speckit": "specify", "openspec": "openspec"}[provider]
	installToolBinary(t, filepath.Join(directory, executableFilename("workflow-test-tool")), filepath.Join(directory, executableFilename(name)))
}

func installToolBinary(t *testing.T, source, destination string) {
	t.Helper()
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func executableFilename(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func executeCLI(t *testing.T, binary, directory string, environment []string, args ...string) (int, string, string) {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Dir = directory
	if environment == nil {
		environment = portugueseTestEnvironment()
	}
	command.Env = environment
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	if err == nil {
		return 0, stdout.String(), stderr.String()
	}
	exit, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("executar CLI: %v", err)
	}
	return exit.ExitCode(), stdout.String(), stderr.String()
}

func replaceEnvironment(environment []string, name, value string) []string {
	return append(removeEnvironment(environment, name), name+"="+value)
}

func removeEnvironment(environment []string, name string) []string {
	prefix := name + "="
	filtered := make([]string, 0, len(environment))
	for _, entry := range environment {
		if !strings.EqualFold(strings.SplitN(entry, "=", 2)[0]+"=", prefix) {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

func gitOutput(t *testing.T, repository string, args ...string) string {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-C", repository}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, output)
	}
	return strings.TrimSpace(string(output))
}

func samePath(left, right string) bool {
	if resolved, err := filepath.EvalSymlinks(left); err == nil {
		left = resolved
	}
	if resolved, err := filepath.EvalSymlinks(right); err == nil {
		right = resolved
	}
	return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
}

func displayPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Clean(path)
}

func containsPathAlias(text, path string) bool {
	return strings.Contains(text, filepath.Clean(path)) || strings.Contains(text, displayPath(path))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func createRestoreGitRepository(t *testing.T, files map[string]string) string {
	t.Helper()
	repository := t.TempDir()
	gitOutput(t, repository, "init", "--quiet")
	gitOutput(t, repository, "config", "user.email", "restore@example.com")
	gitOutput(t, repository, "config", "user.name", "Restore Test")
	for name, content := range files {
		path := filepath.Join(repository, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitOutput(t, repository, "add", ".")
	gitOutput(t, repository, "commit", "--quiet", "-m", "fixture")
	return repository
}

func TestCLIReportsRegisteredRepositoriesAcrossCommands(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	parent := t.TempDir()
	root := initWorkspaceWithCLI(t, binary, parent, "example")
	for _, name := range []string{"frontend", "infra"} {
		path := filepath.Join(parent, name)
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		gitOutput(t, path, "init", "--quiet")
		if status, _, stderr := executeCLI(t, binary, root, nil, "link", "../"+name, "--as", name); status != 0 {
			t.Fatalf("registro de %s: status = %d stderr = %q", name, status, stderr)
		}
	}

	t.Run("status lista os quatro repositorios", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, root, nil, "status")
		if status != 0 || stderr != "" {
			t.Fatalf("status = %d stderr = %q", status, stderr)
		}
		for _, name := range []string{"Knowledge", "frontend", "infra"} {
			if !strings.Contains(stdout, name) {
				t.Fatalf("status não lista %q:\n%s", name, stdout)
			}
		}
		if strings.Contains(stdout, "missing message") {
			t.Fatalf("rótulo não resolvido:\n%s", stdout)
		}
	})

	t.Run("doctor emite um check por repositorio", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, root, nil, "doctor")
		if status != 0 || stderr != "" {
			t.Fatalf("status = %d stderr = %q", status, stderr)
		}
		if !strings.Contains(stdout, "(frontend)") || !strings.Contains(stdout, "(infra)") {
			t.Fatalf("doctor não nomeia as entradas:\n%s", stdout)
		}
	})

	t.Run("context lista disponiveis e marca selecionados", func(t *testing.T) {
		decode := func(args ...string) map[string]any {
			status, stdout, stderr := executeCLI(t, binary, root, nil, args...)
			if stderr != "" {
				t.Fatalf("%v: status = %d stderr = %q", args, status, stderr)
			}
			var report map[string]any
			if err := json.Unmarshal([]byte(stdout), &report); err != nil {
				t.Fatalf("%v: JSON inválido: %v", args, err)
			}
			return report
		}
		available := decode("context", "--json")["repositories"].([]any)
		if len(available) != 2 {
			t.Fatalf("repositories = %#v", available)
		}
		for _, entry := range available {
			if entry.(map[string]any)["selected"].(bool) {
				t.Fatalf("selecionado sem --repo: %#v", entry)
			}
		}
		selected := decode("context", "--json", "--repo", "frontend")["repositories"].([]any)
		if !selected[0].(map[string]any)["selected"].(bool) || selected[1].(map[string]any)["selected"].(bool) {
			t.Fatalf("seleção = %#v", selected)
		}
		unknown := decode("context", "--json", "--repo", "fantasma")
		if unknown["status"] != "invalid" || unknown["repositories"] != nil {
			t.Fatalf("contexto parcial emitido: %#v", unknown)
		}
	})

	t.Run("vinculo quebrado e reportado sem impedir os demais", func(t *testing.T) {
		if err := os.Rename(filepath.Join(parent, "infra"), filepath.Join(parent, "infra-movido")); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = os.Rename(filepath.Join(parent, "infra-movido"), filepath.Join(parent, "infra"))
		})
		status, stdout, stderr := executeCLI(t, binary, root, nil, "status")
		if status != 0 || stderr != "" {
			t.Fatalf("status abortou: %d %q", status, stderr)
		}
		if !strings.Contains(stdout, "frontend") || !strings.Contains(stdout, "infra") {
			t.Fatalf("relato interrompido:\n%s", stdout)
		}
		if doctorStatus, _, _ := executeCLI(t, binary, root, nil, "doctor"); doctorStatus == 0 {
			t.Fatal("doctor considerou saudável um workspace com vínculo quebrado")
		}
	})

	t.Run("uso invalido de --repo", func(t *testing.T) {
		for _, args := range [][]string{
			{"context", "--repo"},
			{"context", "--repo", "--json"},
			{"context", "--desconhecida"},
		} {
			status, stdout, _ := executeCLI(t, binary, root, nil, args...)
			if status != 2 || stdout != "" {
				t.Fatalf("%v: status = %d stdout = %q", args, status, stdout)
			}
		}
	})
}
