package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/localization"
)

func TestCLIWorkflowInitPendingResumeIdempotentAndFailure(t *testing.T) {
	binary := buildCLI(t)

	t.Run("configured speckit", func(t *testing.T) {
		tools := buildWorkflowTools(t, "speckit", false)
		parent := t.TempDir()
		status, stdout, stderr := executeCLI(t, binary, parent, replaceEnvironment(portugueseTestEnvironment(), "PATH", tools), "init", "spec", "--workflow", "speckit")
		knowledge := filepath.Join(parent, "spec", "knowledge")
		if status != 0 || !strings.HasSuffix(stdout, "Workflow: speckit\nSetup: concluído\n") || stderr != "" {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		for _, path := range []string{filepath.Join(knowledge, ".specify", "init-options.json"), filepath.Join(knowledge, "specs", ".gitkeep")} {
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
		}
	})

	t.Run("configured openspec", func(t *testing.T) {
		tools := buildWorkflowTools(t, "openspec", false)
		parent := t.TempDir()
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)
		status, stdout, stderr := executeCLI(t, binary, parent, environment, "init", "example", "--workflow", "openspec")
		knowledge := filepath.Join(parent, "example", "knowledge")
		lines := strings.Split(stdout, "\n")
		if status != 0 || stderr != "" || len(lines) != 5 || lines[0] != `Workspace "example" criado.` ||
			!samePath(strings.TrimPrefix(lines[1], "Knowledge: "), knowledge) ||
			lines[2] != "Workflow: openspec" || lines[3] != "Setup: concluído" || lines[4] != "" {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(knowledge, "openspec", "config.yaml")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(knowledge, "specs")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("specs top-level existe: %v", err)
		}
		if strings.Contains(readFile(t, filepath.Join(knowledge, "openspec", "record")), "SECRET") {
			t.Fatal("segredo chegou ao provider")
		}
	})

	t.Run("pending resume and no-op", func(t *testing.T) {
		tools := buildWorkflowTools(t, "", false)
		parent := t.TempDir()
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)
		status, stdout, stderr := executeCLI(t, binary, parent, environment, "init", "pending", "--workflow", "speckit")
		root := filepath.Join(parent, "pending")
		if status != 0 || !strings.Contains(stdout, "Setup: pendente") || !strings.Contains(stderr, `aviso: executável "specify" não encontrado`) {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		installWorkflowTool(t, tools, "speckit")
		nested := filepath.Join(root, "knowledge", "product")
		status, stdout, stderr = executeCLI(t, binary, nested, environment, "workflow", "setup")
		knowledge := filepath.Join(root, "knowledge")
		expected := "Workflow: speckit\nKnowledge: " + displayPath(knowledge) + "\nSetup concluído.\n"
		if status != 0 || stdout != expected || stderr != "" {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		before := snapshotTree(t, root)
		status, stdout, stderr = executeCLI(t, binary, nested, environment, "workflow", "setup")
		if status != 0 || stdout != "Workflow: speckit\nKnowledge: "+displayPath(knowledge)+"\nNenhuma alteração necessária.\n" || stderr != "" || !reflect.DeepEqual(before, snapshotTree(t, root)) {
			t.Fatalf("no-op status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
	})

	t.Run("safe provider failure preserves base", func(t *testing.T) {
		tools := buildWorkflowTools(t, "speckit", true)
		parent := t.TempDir()
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)
		environment = append(environment, "CERNE_SECRET_TOKEN=SECRET-value")
		status, stdout, stderr := executeCLI(t, binary, parent, environment, "init", "failed", "--workflow", "speckit")
		root := filepath.Join(parent, "failed")
		if status != 1 || stdout != "" || strings.Contains(stderr, "SECRET") || !strings.Contains(stderr, "provider não concluiu") {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(root, "knowledge", "cerne.json")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(root, "knowledge", ".git")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(root, "knowledge", ".specify")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("raiz parcial existe: %v", err)
		}
		runs, err := os.ReadDir(filepath.Join(root, "knowledge", "runs"))
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) != 2 {
			t.Fatalf("runs=%v", runs)
		}
	})
}

func TestCLIWorkflowSetupProviderUsageAndMissingTool(t *testing.T) {
	binary := buildCLI(t)
	parent := t.TempDir()
	environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", buildWorkflowTools(t, "", false))
	status, _, stderr := executeCLI(t, binary, parent, environment, "init", "example")
	if status != 0 || stderr != "" {
		t.Fatalf("init status=%d stderr=%q", status, stderr)
	}
	root := filepath.Join(parent, "example")
	manifestPath := filepath.Join(root, "knowledge", "cerne.json")
	before := readFile(t, manifestPath)
	for _, args := range [][]string{
		{"workflow", "setup", "--provider"},
		{"workflow", "setup", "--provider", "other"},
		{"workflow", "setup", "--provider", "speckit", "--provider", "openspec"},
		{"workflow", "setup", "--provider", "openspec", "--runtime", "codex"},
		{"workflow", "setup", "--runtime", "codex", "--provider", "openspec"},
	} {
		status, _, stderr = executeCLI(t, binary, root, environment, args...)
		if status != 2 || readFile(t, manifestPath) != before {
			t.Fatalf("args=%v status=%d stderr=%q", args, status, stderr)
		}
	}
	status, _, stderr = executeCLI(t, binary, root, environment, "workflow", "setup", "--provider", "speckit")
	if status != 1 || !strings.Contains(stderr, "specify") || !strings.Contains(stderr, "cerne workflow setup --provider speckit") || readFile(t, manifestPath) != before {
		t.Fatalf("missing tool: status=%d stderr=%q", status, stderr)
	}
}

func TestCLISpecKitAgentDiscovery(t *testing.T) {
	binary := buildCLI(t)

	t.Run("init codex creates root bridge and keeps manifest neutral", func(t *testing.T) {
		tools := buildWorkflowTools(t, "speckit", false)
		parent := t.TempDir()
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)
		status, stdout, stderr := executeCLI(t, binary, parent, environment, "init", "codex-project", "--workflow", "speckit", "--runtime", "codex")
		root := filepath.Join(parent, "codex-project")
		knowledge := filepath.Join(root, "knowledge")
		lines := strings.Split(stdout, "\n")
		if status != 0 || stderr != "" || len(lines) != 7 || lines[0] != `Workspace "codex-project" criado.` ||
			!samePath(strings.TrimPrefix(lines[1], "Knowledge: "), knowledge) ||
			lines[2] != "Workflow: speckit" || lines[3] != "Setup: concluído" ||
			lines[4] != "Agent: codex" || lines[5] != "Descoberta: pronta" || lines[6] != "" {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		for _, path := range []string{
			filepath.Join(knowledge, ".agents", "skills", "speckit-analyze", "SKILL.md"),
			filepath.Join(root, ".agents", "skills", "speckit-analyze", "SKILL.md"),
			filepath.Join(knowledge, ".specify", "init-options.json"),
		} {
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
		}
		manifest := readFile(t, filepath.Join(knowledge, "cerne.json"))
		if strings.Contains(manifest, "agent") || !strings.Contains(manifest, `"provider": "speckit"`) {
			t.Fatalf("manifesto inválido: %s", manifest)
		}
		bridge := readFile(t, filepath.Join(root, ".agents", "skills", "speckit-analyze", "SKILL.md"))
		if !strings.Contains(bridge, "knowledge/.agents/skills/speckit-analyze/SKILL.md") || strings.Contains(bridge, root) {
			t.Fatalf("ponte inválida: %s", bridge)
		}
	})

	t.Run("workflow setup claude refreshes local discovery", func(t *testing.T) {
		tools := buildWorkflowTools(t, "speckit", false)
		parent := t.TempDir()
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)
		status, _, stderr := executeCLI(t, binary, parent, environment, "init", "restored", "--workflow", "speckit", "--runtime", "codex")
		if status != 0 || stderr != "" {
			t.Fatalf("init status=%d stderr=%q", status, stderr)
		}
		root := filepath.Join(parent, "restored")
		if err := os.MkdirAll(filepath.Join(root, "source"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "source", "keep.txt"), []byte("keep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		sourceBefore := snapshotTree(t, filepath.Join(root, "source"))
		status, stdout, stderr := executeCLI(t, binary, filepath.Join(root, "knowledge", "product"), environment, "workflow", "setup", "--runtime", "claude")
		expected := "Workflow: speckit\nKnowledge: " + displayPath(filepath.Join(root, "knowledge")) + "\nNenhuma alteração necessária.\nAgent: claude\nDescoberta: pronta\n"
		if status != 0 || stdout != expected || stderr != "" {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "speckit-analyze", "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(sourceBefore, snapshotTree(t, filepath.Join(root, "source"))) {
			t.Fatal("source alterado")
		}
		if strings.Contains(readFile(t, filepath.Join(root, "knowledge", "cerne.json")), "agent") {
			t.Fatal("agente persistido no manifesto")
		}
	})

	t.Run("missing provider creates no fake bridge", func(t *testing.T) {
		tools := buildWorkflowTools(t, "", false)
		parent := t.TempDir()
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)
		status, stdout, stderr := executeCLI(t, binary, parent, environment, "init", "pending", "--workflow", "speckit", "--runtime", "codex")
		root := filepath.Join(parent, "pending")
		if status != 0 || !strings.Contains(stdout, "Setup: pendente") || strings.Contains(stdout, "Agent:") ||
			!strings.Contains(stderr, `cerne workflow setup --runtime codex`) {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(root, ".agents")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("ponte falsa criada: %v", err)
		}
		status, stdout, stderr = executeCLI(t, binary, root, environment, "workflow", "setup", "--runtime", "codex")
		if status != 1 || stdout != "" || !strings.Contains(stderr, `executável "specify" não encontrado`) {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(root, ".agents")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("ponte falsa criada no setup: %v", err)
		}
	})

	t.Run("provider failure with agent creates no fake bridge", func(t *testing.T) {
		tools := buildWorkflowTools(t, "speckit", true)
		parent := t.TempDir()
		environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)
		status, stdout, stderr := executeCLI(t, binary, parent, environment, "init", "failed", "--workflow", "speckit", "--runtime", "codex")
		root := filepath.Join(parent, "failed")
		if status != 1 || stdout != "" || strings.Contains(stderr, "SECRET") || !strings.Contains(stderr, "provider não concluiu") {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(root, ".agents")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("ponte falsa criada: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, "knowledge", ".git")); err != nil {
			t.Fatal(err)
		}
	})
}

func TestCLIWorkflowSetupRuntimeAndAgentStdoutIsIdentical(t *testing.T) {
	binary := buildCLI(t)
	tools := buildWorkflowTools(t, "speckit", false)
	environment := replaceEnvironment(portugueseTestEnvironment(), "PATH", tools)

	parentNew := t.TempDir()
	executeCLI(t, binary, parentNew, environment, "init", "project", "--workflow", "speckit")
	rootNew := filepath.Join(parentNew, "project")
	executeCLI(t, binary, rootNew, environment, "workflow", "setup")
	statusNew, stdoutNew, stderrNew := executeCLI(t, binary, rootNew, environment, "workflow", "setup", "--runtime", "codex")

	parentOld := t.TempDir()
	executeCLI(t, binary, parentOld, environment, "init", "project", "--workflow", "speckit")
	rootOld := filepath.Join(parentOld, "project")
	executeCLI(t, binary, rootOld, environment, "workflow", "setup")
	statusOld, stdoutOld, stderrOld := executeCLI(t, binary, rootOld, environment, "workflow", "setup", "--agent", "codex")

	if statusNew != 0 || statusOld != 0 {
		t.Fatalf("statusNew=%d statusOld=%d", statusNew, statusOld)
	}
	if stderrNew != "" {
		t.Fatalf("--runtime must not warn: stderr=%q", stderrNew)
	}
	if stderrOld != "aviso: --agent está depreciada; use --runtime codex\n" {
		t.Fatalf("--agent must warn naming --runtime: stderr=%q", stderrOld)
	}
	stripKnowledgeLine := func(s string) string {
		var out []string
		for _, line := range strings.Split(s, "\n") {
			if strings.HasPrefix(line, "Knowledge:") {
				continue
			}
			out = append(out, line)
		}
		return strings.Join(out, "\n")
	}
	if stripKnowledgeLine(stdoutNew) != stripKnowledgeLine(stdoutOld) {
		t.Fatalf("stdout diverges between --runtime and --agent:\nnew=%q\nold=%q", stdoutNew, stdoutOld)
	}
}

func TestCLIWorkflowUsageAndHelp(t *testing.T) {
	binary := buildCLI(t)
	for _, args := range [][]string{
		{"init", "example", "--workflow"},
		{"init", "example", "--workflow", "other"},
		{"init", "example", "--workflow", "speckit", "extra"},
		{"init", "--workflow", "speckit", "example"},
		{"init", "example", "--agent", "codex"},
		{"init", "example", "--workflow", "openspec", "--agent", "codex"},
		{"init", "example", "--workflow", "speckit", "--agent", "generic"},
		{"init", "example", "--workflow", "speckit", "--agent", "codex", "--agent", "claude"},
		{"workflow", "setup", "extra"},
		{"workflow", "setup", "--agent"},
		{"workflow", "setup", "--agent", "generic"},
		{"workflow", "setup", "--agent", "codex", "extra"},
	} {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, args...)
		if status != 2 || stdout != "" || !strings.Contains(stderr, "uso:") {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", args, status, stdout, stderr)
		}
	}
	status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "workflow", "--help")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne workflow setup --runtime <codex|claude>") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	parent := t.TempDir()
	root := initWorkspaceWithCLI(t, binary, parent, "legacy")
	status, stdout, stderr = executeCLI(t, binary, root, nil, "workflow", "setup")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "workflow não configurado") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func TestAgentIntegrationCorrectionsCiteWorkflowSetup(t *testing.T) {
	for _, test := range []struct {
		language localization.Language
		code     string
		want     string
	}{
		{localization.PortugueseBrazil, "agent-integration-failed", "correção: atualize o provider e rode de novo cerne workflow setup --runtime <claude|codex>\n"},
		{localization.PortugueseBrazil, "agent-integration-incomplete", "correção: instale uma versão compatível do provider e rode de novo cerne workflow setup --runtime <claude|codex>\n"},
		{localization.English, "agent-integration-failed", "correction: update the provider and run cerne workflow setup --runtime <claude|codex> again\n"},
		{localization.English, "agent-integration-incomplete", "correction: install a compatible provider version and run cerne workflow setup --runtime <claude|codex> again\n"},
	} {
		var output strings.Builder
		renderFailure(&output, localizer{language: test.language}, "workflow", test.code, "", "", "")
		if !strings.HasSuffix(output.String(), test.want) {
			t.Errorf("%s %s: %q", test.language, test.code, output.String())
		}
	}
}
