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
)

func TestCLIInitSuccess(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}

	binary := buildCLI(t)
	parent := t.TempDir()
	command := exec.Command(binary, "--lang", "pt-BR", "init", "example")
	command.Dir = parent
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr

	if err := command.Run(); err != nil {
		t.Fatalf("cerne init: %v\nstderr: %s", err, stderr.String())
	}

	knowledge := filepath.Join(parent, "example", "knowledge")
	lines := strings.Split(stdout.String(), "\n")
	if len(lines) != 3 || lines[0] != `Workspace "example" criado.` ||
		!samePath(strings.TrimPrefix(lines[1], "Knowledge: "), knowledge) || lines[2] != "" {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if entries, _ := os.ReadDir(filepath.Join(parent, "example")); len(entries) != 1 {
		t.Fatalf("init criou pastas além do knowledge: %v", entries)
	}
	if !strings.Contains(readFile(t, filepath.Join(knowledge, "cerne.json")), `"repositories": []`) {
		t.Fatal("manifesto sem lista vazia de repositórios")
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if !strings.HasPrefix(readFile(t, filepath.Join(knowledge, "README.md")), "# Conhecimento de example\n") {
		t.Fatal("README inicial do knowledge ausente")
	}
	if !samePath(gitOutput(t, knowledge, "rev-parse", "--show-toplevel"), knowledge) {
		t.Fatal("raiz Git de knowledge incorreta")
	}
	for _, repository := range []string{knowledge} {
		if gitOutput(t, repository, "remote") != "" {
			t.Fatalf("%s possui remoto", repository)
		}
		if gitOutput(t, repository, "rev-list", "--all", "--count") != "0" {
			t.Fatalf("%s possui commits", repository)
		}
	}
}

func TestCLIInitReadmeUsesEffectiveLanguage(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}

	binary := buildCLI(t)
	home := t.TempDir()
	environment := skillHomeEnvironment(home)
	status, _, stderr := executeCLI(t, binary, t.TempDir(), environment, "config", "set", "language", "pt-BR")
	if status != 0 || stderr != "" {
		t.Fatalf("config: status=%d stderr=%q", status, stderr)
	}

	parent := t.TempDir()
	status, _, stderr = executeCLI(t, binary, parent, environment, "init", "portuguese")
	portuguese := readFile(t, filepath.Join(parent, "portuguese", "knowledge", "README.md"))
	if status != 0 || stderr != "" || !strings.HasPrefix(portuguese, "# Conhecimento de portuguese\n") ||
		!strings.Contains(portuguese, "/docs/pt-BR/getting-started.md") {
		t.Fatalf("README pt-BR: status=%d stderr=%q\n%s", status, stderr, portuguese)
	}

	status, _, stderr = executeCLI(t, binary, parent, environment, "--lang", "en", "init", "english")
	english := readFile(t, filepath.Join(parent, "english", "knowledge", "README.md"))
	if status != 0 || stderr != "" || !strings.HasPrefix(english, "# english knowledge\n") ||
		!strings.Contains(english, "/docs/en/getting-started.md") {
		t.Fatalf("README en: status=%d stderr=%q\n%s", status, stderr, english)
	}

	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), environment, "config", "get", "language")
	if status != 0 || stdout != "Idioma salvo: pt-BR\n" || stderr != "" {
		t.Fatalf("preferência mudou: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func TestCLIStableContractAndPortablePath(t *testing.T) {
	binary := buildCLI(t)

	t.Run("help", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "init", "--help")
		if status != 0 || stdout != initHelp || !strings.Contains(stdout, "<raiz>/<nome>") || stderr != "" {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("missing argument", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "init")
		expected := "erro: argumento inválido\nuso: cerne init <project-name> [--source <caminho> | --clone <origem>] [--workflow <speckit|openspec> [--runtime <codex|claude>]]\n"
		if status != 2 || stdout != "" || stderr != expected {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
	})

	t.Run("spaces and Unicode in current path", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "área com espaços")
		if err := os.Mkdir(parent, 0o755); err != nil {
			t.Fatal(err)
		}
		status, stdout, stderr := executeCLI(t, binary, parent, nil, "init", "portable")
		knowledge := filepath.Join(parent, "portable", "knowledge")
		lines := strings.Split(stdout, "\n")
		if status != 0 || len(lines) != 3 || lines[0] != `Workspace "portable" criado.` ||
			!samePath(strings.TrimPrefix(lines[1], "Knowledge: "), knowledge) || lines[2] != "" || stderr != "" {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
		if !samePath(gitOutput(t, knowledge, "rev-parse", "--show-toplevel"), knowledge) {
			t.Fatal("raízes Git incorretas em caminho portátil")
		}
	})
}

func TestCLIFailures(t *testing.T) {
	binary := buildCLI(t)

	t.Run("invalid name", func(t *testing.T) {
		parent := t.TempDir()
		status, stdout, stderr := executeCLI(t, binary, parent, nil, "init", "../invalid")
		if status != 2 || stdout != "" {
			t.Fatalf("status = %d, stdout = %q", status, stdout)
		}
		if !strings.Contains(stderr, "erro:") || !strings.Contains(stderr, "uso: cerne init <project-name>") {
			t.Fatalf("stderr = %q", stderr)
		}
	})

	t.Run("non-empty destination", func(t *testing.T) {
		parent := t.TempDir()
		target := filepath.Join(parent, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		sentinel := filepath.Join(target, "sentinel")
		if err := os.WriteFile(sentinel, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		status, stdout, stderr := executeCLI(t, binary, parent, nil, "init", "target")
		if status != 1 || stdout != "" || readFile(t, sentinel) != "keep" {
			t.Fatalf("status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
		}
		if !strings.Contains(stderr, "erro:") || !strings.Contains(stderr, "correção:") ||
			!strings.Contains(stderr, "inexistente ou vazio") {
			t.Fatalf("stderr = %q", stderr)
		}
	})

	t.Run("Git missing", func(t *testing.T) {
		parent := t.TempDir()
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", t.TempDir())
		status, stdout, stderr := executeCLI(t, binary, parent, environment, "init", "target")
		if status != 1 || stdout != "" {
			t.Fatalf("status = %d, stdout = %q", status, stdout)
		}
		if !strings.Contains(stderr, "Git") || !strings.Contains(stderr, "PATH") ||
			!strings.Contains(stderr, "correção:") {
			t.Fatalf("stderr = %q", stderr)
		}
		if _, err := os.Lstat(filepath.Join(parent, "target")); !os.IsNotExist(err) {
			t.Fatalf("workspace parcial encontrado: %v", err)
		}
	})
}

func TestCLIInitWithExistingLocalSource(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	parent := t.TempDir()
	source := filepath.Join(parent, "existing-code")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, source, "init", "--quiet")
	gitOutput(t, source, "config", "user.email", "test@example.com")
	gitOutput(t, source, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(source, "tracked.txt"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, source, "add", "tracked.txt")
	gitOutput(t, source, "commit", "-m", "initial")
	worktree := filepath.Join(parent, "linked-worktree")
	gitOutput(t, source, "worktree", "add", "--quiet", worktree)
	before := snapshotTreeWithoutGit(t, source)
	worktreeBefore := snapshotTreeWithoutGit(t, worktree)
	input, err := filepath.Rel(parent, source)
	if err != nil {
		t.Fatal(err)
	}
	status, stdout, stderr := executeCLI(t, binary, parent, nil, "init", "linked", "--source", input)
	root := filepath.Join(parent, "linked")
	lines := strings.Split(stdout, "\n")
	if status != 0 || stderr != "" || len(lines) != 4 || lines[0] != `Workspace "linked" criado.` ||
		!samePath(strings.TrimPrefix(lines[1], "Knowledge: "), filepath.Join(root, "knowledge")) ||
		!samePath(strings.TrimPrefix(lines[2], "Repositório existing-code vinculado: "), source) || lines[3] != "" {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "source")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source interno criado: %v", err)
	}
	if !reflect.DeepEqual(before, snapshotTreeWithoutGit(t, source)) {
		t.Fatal("source externo foi alterado")
	}
	status, _, stderr = executeCLI(t, binary, root, nil, "doctor")
	if status != 0 || stderr != "" {
		t.Fatalf("doctor status=%d stderr=%q", status, stderr)
	}

	status, stdout, stderr = executeCLI(t, binary, parent, nil, "init", "from-worktree", "--source", worktree)
	lines = strings.Split(stdout, "\n")
	if status != 0 || stderr != "" || len(lines) != 4 ||
		!samePath(strings.TrimPrefix(lines[2], "Repositório linked-worktree vinculado: "), worktree) {
		t.Fatalf("worktree status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	if !reflect.DeepEqual(worktreeBefore, snapshotTreeWithoutGit(t, worktree)) || !reflect.DeepEqual(before, snapshotTreeWithoutGit(t, source)) {
		t.Fatal("init com worktree alterou o repositório")
	}
}

func TestCLIInitRejectsInvalidLocalSourcesWithoutWorkspace(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	parent := t.TempDir()
	file := filepath.Join(parent, "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(parent, "bare.git")
	if output, err := exec.Command("git", "init", "--bare", "--quiet", bare).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v: %s", err, output)
	}
	repository := filepath.Join(parent, "repository")
	if err := os.Mkdir(repository, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, repository, "init", "--quiet")
	if err := os.Mkdir(filepath.Join(repository, "subdirectory"), 0o755); err != nil {
		t.Fatal(err)
	}
	for index, source := range []string{filepath.Join(parent, "missing"), file, bare, filepath.Join(repository, "subdirectory"), repository} {
		name := "invalid-" + strconv.Itoa(index)
		directory := parent
		if source == repository {
			directory = repository
			source = "."
		}
		status, stdout, stderr := executeCLI(t, binary, directory, nil, "init", name, "--source", source)
		if status != 1 || stdout != "" || !strings.Contains(stderr, "correção:") {
			t.Fatalf("source=%q status=%d stdout=%q stderr=%q", source, status, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(directory, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("source=%q criou workspace: %v", source, err)
		}
	}
}

func TestCLIInitClonePopulatedAndEmptyLocalOrigins(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	for _, populated := range []bool{true, false} {
		t.Run(map[bool]string{true: "populated", false: "empty"}[populated], func(t *testing.T) {
			parent := t.TempDir()
			origin := filepath.Join(parent, "sensitive-origin")
			if err := os.Mkdir(origin, 0o755); err != nil {
				t.Fatal(err)
			}
			gitOutput(t, origin, "init", "--quiet")
			if populated {
				gitOutput(t, origin, "config", "user.email", "test@example.com")
				gitOutput(t, origin, "config", "user.name", "Test")
				if err := os.WriteFile(filepath.Join(origin, "tracked.txt"), []byte("history\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				gitOutput(t, origin, "add", "tracked.txt")
				gitOutput(t, origin, "commit", "-m", "initial")
				gitOutput(t, origin, "tag", "v-test")
			}
			before := snapshotTree(t, origin)
			status, stdout, stderr := executeCLI(t, binary, parent, nil, "init", "cloned", "--clone", origin)
			root := filepath.Join(parent, "cloned")
			source := filepath.Join(root, "sensitive-origin")
			if status != 0 || stderr != "" || !strings.Contains(stdout, "Repositório sensitive-origin clonado: ") || strings.Contains(stdout, origin) {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
			}
			if !samePath(gitOutput(t, source, "rev-parse", "--show-toplevel"), source) || gitOutput(t, source, "remote") != "origin" {
				t.Fatal("clone ou remoto inválido")
			}
			if populated {
				if gitOutput(t, source, "rev-list", "--all", "--count") != "1" || gitOutput(t, source, "tag", "--list") != "v-test" {
					t.Fatal("histórico incompleto")
				}
			} else if gitOutput(t, source, "rev-list", "--all", "--count") != "0" {
				t.Fatal("clone vazio ganhou commit")
			}
			if !reflect.DeepEqual(before, snapshotTree(t, origin)) {
				t.Fatal("origem alterada")
			}
			audit := readFile(t, filepath.Join(root, "knowledge", "runs", "source-clone.json"))
			if !strings.Contains(audit, `"status": "succeeded"`) || strings.Contains(audit, origin) {
				t.Fatalf("auditoria=%s", audit)
			}
			for _, command := range []string{"doctor", "status"} {
				status, _, stderr := executeCLI(t, binary, root, nil, command)
				if status != 0 || stderr != "" {
					t.Fatalf("%s status=%d stderr=%q", command, status, stderr)
				}
			}
		})
	}
}

func TestCLIInitSourceSelectionRejectsInvalidShapesAndOriginsWithoutEffects(t *testing.T) {
	binary := buildCLI(t)
	environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", t.TempDir())
	for _, args := range [][]string{
		{"init", "example", "--source"}, {"init", "example", "--clone"},
		{"init", "example", "--source", "path", "--clone", "origin"},
		{"init", "example", "--source", "path", "--clone", "origin", "--workflow", "speckit"},
		{"init", "example", "--workflow", "speckit", "--workflow", "openspec"},
		{"init", "--source", "path", "example"}, {"init", "example", "--source", "--clone"},
		{"init", "example", "--clone", "https://user:secret@example.com/repo"},
		{"init", "example", "--clone", "http://example.com/repo"},
		{"init", "example", "--clone", "--upload-pack=evil"},
	} {
		parent := t.TempDir()
		status, stdout, stderr := executeCLI(t, binary, parent, environment, args...)
		if status != 2 || stdout != "" || !strings.Contains(stderr, "uso: cerne init") {
			t.Fatalf("args=%q status=%d stdout=%q stderr=%q", args, status, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(parent, "example")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("args=%q criou workspace: %v", args, err)
		}
	}
}

func TestCLIInitCombinesWorkflowWithEitherSourceMode(t *testing.T) {
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	for _, test := range []struct {
		name, provider, sourceLabel, marker string
		clone                               bool
	}{
		{"local", "speckit", "Repositório origin vinculado:", ".specify/init-options.json", false},
		{"clone", "openspec", "Repositório origin clonado:", "openspec/config.yaml", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := t.TempDir()
			source := filepath.Join(parent, "origin")
			if err := os.Mkdir(source, 0o755); err != nil {
				t.Fatal(err)
			}
			gitOutput(t, source, "init", "--quiet")
			before := snapshotTree(t, source)
			tools := buildWorkflowTools(t, test.provider, false)
			environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)
			environment = replaceEnvironment(environment, "CERNE_TEST_REAL_GIT", realGit)
			args := []string{"init", "example", "--workflow", test.provider, "--source", source}
			if test.clone {
				args = []string{"init", "example", "--clone", source, "--workflow", test.provider}
			}
			status, stdout, stderr := executeCLI(t, binary, parent, environment, args...)
			knowledge := filepath.Join(parent, "example", "knowledge")
			sourcePath := source
			if test.clone {
				sourcePath = filepath.Join(parent, "example", "origin")
			}
			lines := strings.Split(stdout, "\n")
			if status != 0 || stderr != "" || len(lines) != 6 || lines[0] != `Workspace "example" criado.` ||
				!samePath(strings.TrimPrefix(lines[1], "Knowledge: "), knowledge) ||
				!samePath(strings.TrimPrefix(lines[2], test.sourceLabel+" "), sourcePath) ||
				lines[3] != "Workflow: "+test.provider || lines[4] != "Setup: concluído" || lines[5] != "" {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
			}
			if !reflect.DeepEqual(before, snapshotTree(t, source)) {
				t.Fatal("source informado foi alterado")
			}
			if _, err := os.Stat(filepath.Join(knowledge, filepath.FromSlash(test.marker))); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(readFile(t, filepath.Join(knowledge, "cerne.json")), `"provider": "`+test.provider+`"`) {
				t.Fatal("workflow ausente do manifesto")
			}
		})
	}
}

func TestCLIInitSourceSelectionOperationalFailures(t *testing.T) {
	binary := buildCLI(t)

	t.Run("Git missing for local source", func(t *testing.T) {
		parent := t.TempDir()
		source := filepath.Join(parent, "source")
		if err := os.Mkdir(source, 0o755); err != nil {
			t.Fatal(err)
		}
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", t.TempDir())
		status, stdout, stderr := executeCLI(t, binary, parent, environment, "init", "example", "--source", source)
		if status != 1 || stdout != "" || !strings.Contains(stderr, "Git") || !strings.Contains(stderr, "correção:") {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(parent, "example")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("workspace criado: %v", err)
		}
	})

	t.Run("clone process failure is redacted and incomplete", func(t *testing.T) {
		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Skip("Git não está disponível")
		}
		parent := t.TempDir()
		origin := filepath.Join(parent, "token-super-secreto-origin")
		if err := os.Mkdir(origin, 0o755); err != nil {
			t.Fatal(err)
		}
		tools := buildWorkflowTools(t, "", true)
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)
		environment = replaceEnvironment(environment, "CERNE_TEST_REAL_GIT", realGit)
		status, stdout, stderr := executeCLI(t, binary, parent, environment, "init", "example", "--clone", origin)
		root := filepath.Join(parent, "example")
		if status != 1 || stdout != "" || !strings.Contains(stderr, "workspace incompleto") ||
			strings.Contains(stderr, origin) || strings.Contains(stderr, "SECRET") {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		audit := readFile(t, filepath.Join(root, "knowledge", "runs", "source-clone.json"))
		if !strings.Contains(audit, `"failure": "clone-failed"`) || strings.Contains(audit, origin) {
			t.Fatalf("auditoria=%s", audit)
		}
		if _, err := os.Stat(filepath.Join(root, "token-super-secreto-origin")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("clone parcial existe: %v", err)
		}
		status, output, diagnostic := executeCLI(t, binary, root, nil, "doctor")
		if status != 1 || !strings.Contains(output, "Repositório (token-super-secreto-origin): não encontrado") {
			t.Fatalf("doctor não diagnosticou o clone ausente: status=%d stdout=%q stderr=%q", status, output, diagnostic)
		}
	})
}

func TestCLIInitCloneValidatesDerivedNameBeforeEffects(t *testing.T) {
	binary := buildCLI(t)
	for _, origin := range []string{"https://example.invalid/org/knowledge.git", "https://example.invalid/org/a%20b.git"} {
		parent := t.TempDir()
		status, stdout, stderr := executeCLI(t, binary, parent, portugueseTestEnvironment(), "init", "example", "--clone", origin)
		if status != 2 || stdout != "" || !strings.Contains(stderr, "nome do repositório tirado da origem") {
			t.Fatalf("%s: status=%d stdout=%q stderr=%q", origin, status, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(parent, "example")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: workspace criado: %v", origin, err)
		}
	}
}

func TestCLIInitRecordsOriginOfLocalSource(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	binary := buildCLI(t)
	parent := t.TempDir()
	for name, remote := range map[string]string{"app": "https://example.invalid/org/app.git", "secret": "https://token@example.invalid/org/secret.git"} {
		path := filepath.Join(parent, name)
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		gitOutput(t, path, "init", "--quiet")
		gitOutput(t, path, "remote", "add", "origin", remote)
	}
	status, stdout, stderr := executeCLI(t, binary, parent, portugueseTestEnvironment(), "init", "one", "--source", "app")
	manifest := readFile(t, filepath.Join(parent, "one", "knowledge", "cerne.json"))
	if status != 0 || stderr != "" || !strings.Contains(stdout, "Origem registrada para app") || strings.Contains(stdout, "example.invalid") ||
		!strings.Contains(manifest, `"origin": "https://example.invalid/org/app.git"`) {
		t.Fatalf("status=%d stdout=%q stderr=%q manifest=%s", status, stdout, stderr, manifest)
	}
	status, stdout, stderr = executeCLI(t, binary, parent, portugueseTestEnvironment(), "init", "two", "--source", "secret")
	manifest = readFile(t, filepath.Join(parent, "two", "knowledge", "cerne.json"))
	if status != 0 || strings.Contains(stdout+stderr, "token") || strings.Contains(manifest, "origin") || stderr == "" {
		t.Fatalf("status=%d stdout=%q stderr=%q manifest=%s", status, stdout, stderr, manifest)
	}
}

func TestCLIInitRuntimeAndAgentStdoutIsIdentical(t *testing.T) {
	binary := buildCLI(t)
	tools := buildWorkflowTools(t, "speckit", false)
	environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)

	parentNew := t.TempDir()
	statusNew, stdoutNew, stderrNew := executeCLI(t, binary, parentNew, environment, "init", "project", "--workflow", "speckit", "--runtime", "codex")
	parentOld := t.TempDir()
	statusOld, stdoutOld, stderrOld := executeCLI(t, binary, parentOld, environment, "init", "project", "--workflow", "speckit", "--agent", "codex")

	if statusNew != 0 || statusOld != 0 {
		t.Fatalf("statusNew=%d statusOld=%d", statusNew, statusOld)
	}
	if stderrNew != "" {
		t.Fatalf("--runtime must not warn: stderr=%q", stderrNew)
	}
	if stderrOld != "aviso: --agent está depreciada; use --runtime codex\n" {
		t.Fatalf("--agent must warn naming --runtime: stderr=%q", stderrOld)
	}
	stripPathLines := func(s string) string {
		var out []string
		for _, line := range strings.Split(s, "\n") {
			if strings.HasPrefix(line, "Knowledge:") || strings.HasPrefix(line, "Source:") {
				continue
			}
			out = append(out, line)
		}
		return strings.Join(out, "\n")
	}
	if stripPathLines(stdoutNew) != stripPathLines(stdoutOld) {
		t.Fatalf("stdout diverges between --runtime and --agent:\nnew=%q\nold=%q", stdoutNew, stdoutOld)
	}
}
