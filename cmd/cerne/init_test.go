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

const expectedInitHelp = `Inicializa um workspace Cerne com repositórios Git independentes.

Uso:
  cerne init <project-name>
  cerne init <project-name> --source <caminho>
  cerne init <project-name> --clone <origem>
  cerne init <project-name> --workflow <speckit|openspec>
  cerne init <project-name> --workflow speckit --runtime <codex|claude>
  cerne init <project-name> --source <caminho> --workflow <speckit|openspec>
  cerne init <project-name> --clone <origem> --workflow <speckit|openspec>

Nome:
  1 a 255 caracteres ASCII; começa por letra ou número e continua com
  letras, números, ponto, hífen ou sublinhado. Nomes reservados e ponto final
  não são aceitos.

Knowledge:
  Cria README.md com a finalidade das coleções, os limites entre os repositórios
  e os primeiros comandos seguros para inspecionar o workspace, usando o idioma
  efetivo da invocação.

Source:
  Sem flag, cria source como repositório Git vazio. --source vincula a raiz de
  um working tree Git local non-bare, resolvido a partir do diretório atual,
  sem criar source interno nem alterar o repositório informado. --clone aceita
  path local, file, HTTPS ou SSH, inclusive SCP-like, e cria remoto origin.
  --source e --clone são exclusivos; --workflow pode acompanhar qualquer modo.
  As opções ficam após o nome e combinações aceitam qualquer ordem.

Clone:
  HTTP, git://, ext::, helpers desconhecidos, opções, credenciais embutidas,
  query e fragmento são recusados. O clone é completo, sem submódulos, usa o
  checkout padrão e pode seguir redirects, autenticação externa e filtros já
  configurados no Git. Prompts controláveis pelo Git ficam desabilitados;
  helpers externos ainda podem falhar ou ter comportamento próprio.

Workflow:
  Sem a opção, mantém o layout padrão em knowledge/specs. Spec Kit também usa
  specs e cria .specify. OpenSpec usa openspec/specs e cria openspec.
  --runtime codex|claude pode acompanhar somente --workflow speckit. A escolha
  é local, cria descoberta na raiz do workspace e não entra no manifesto.
  O Cerne usa somente instalações locais existentes, sem instalar agentes,
  atualizar providers ou fornecer credenciais. Se ausente, o setup fica pendente.
  Para instalar a skill global, use cerne skill install <agent> --global.

Efeitos:
  Sempre cria knowledge como Git independente. O destino deve estar ausente ou
  vazio e nunca é substituído. Antes do clone, falhas revertem os artefatos da
  tentativa. Cada clone iniciado cria runs/source-clone.json antes do Git; uma
  falha posterior preserva knowledge e a auditoria, remove somente o staging
  privado e pode deixar o workspace incompleto. A origem e a saída Git não são
  gravadas na auditoria. Nenhum modo autoriza push, merge ou publicação.

Saídas:
  Sucesso e ajuda usam stdout. Erros usam stderr.
  Status 0: sucesso ou ajuda; 1: falha operacional; 2: uso ou nome inválido.

Erros:
  Status 1 após o clone pode preservar um source já promovido se a auditoria
  final falhar; um source concorrente nunca é substituído. Consulte a correção
  exibida e knowledge/runs/source-clone.json antes de remover ou vincular source.

Exemplos:
  cerne init exemplo
  cerne init exemplo --source ../aplicacao
  cerne init exemplo --clone https://host/organizacao/aplicacao.git
  cerne init exemplo --workflow speckit
  cerne init exemplo --workflow speckit --runtime codex
  cerne init exemplo --clone https://host/organizacao/aplicacao.git --workflow speckit
`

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
	source := filepath.Join(parent, "example", "source")
	lines := strings.Split(stdout.String(), "\n")
	if len(lines) != 4 || lines[0] != `Workspace "example" criado.` ||
		!samePath(strings.TrimPrefix(lines[1], "Knowledge: "), knowledge) ||
		!samePath(strings.TrimPrefix(lines[2], "Source: "), source) || lines[3] != "" {
		t.Fatalf("stdout = %q", stdout.String())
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
	if !samePath(gitOutput(t, source, "rev-parse", "--show-toplevel"), source) {
		t.Fatal("raiz Git de source incorreta")
	}
	for _, repository := range []string{knowledge, source} {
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
		if status != 0 || stdout != expectedInitHelp || stderr != "" {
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
		source := filepath.Join(parent, "portable", "source")
		lines := strings.Split(stdout, "\n")
		if status != 0 || len(lines) != 4 || lines[0] != `Workspace "portable" criado.` ||
			!samePath(strings.TrimPrefix(lines[1], "Knowledge: "), knowledge) ||
			!samePath(strings.TrimPrefix(lines[2], "Source: "), source) || lines[3] != "" || stderr != "" {
			t.Fatalf("status = %d\nstdout = %q\nstderr = %q", status, stdout, stderr)
		}
		if !samePath(gitOutput(t, knowledge, "rev-parse", "--show-toplevel"), knowledge) ||
			!samePath(gitOutput(t, source, "rev-parse", "--show-toplevel"), source) {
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
	source := filepath.Join(parent, "código existente Ω")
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
		!samePath(strings.TrimPrefix(lines[2], "Source vinculado: "), source) || lines[3] != "" {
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
		!samePath(strings.TrimPrefix(lines[2], "Source vinculado: "), worktree) {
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
			source := filepath.Join(root, "source")
			if status != 0 || stderr != "" || !strings.Contains(stdout, "Source clonado:") || strings.Contains(stdout, origin) {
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
		{"local", "speckit", "Source vinculado:", ".specify/init-options.json", false},
		{"clone", "openspec", "Source clonado:", "openspec/config.yaml", true},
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
				sourcePath = filepath.Join(parent, "example", "source")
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
		if _, err := os.Stat(filepath.Join(root, "source")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("source parcial existe: %v", err)
		}
		for _, command := range []string{"doctor", "status"} {
			status, output, diagnostic := executeCLI(t, binary, root, nil, command)
			if status != 1 || !strings.Contains(strings.ToLower(output+diagnostic), "source") {
				t.Fatalf("%s não diagnosticou source ausente: status=%d stdout=%q stderr=%q", command, status, output, diagnostic)
			}
		}
	})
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
