package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillInstallCommand(t *testing.T) {
	binary := buildCLI(t)

	t.Run("help", func(t *testing.T) {
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), nil, "skill", "--help")
		if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne skill install <codex|claude|antigravity>") ||
			!strings.Contains(stdout, "cerne skill install <codex|claude|antigravity> <cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish|ponytail> [--global]") ||
			!strings.Contains(stdout, "ponytail 5.4.0 (MIT)") || !strings.Contains(stdout, "https://github.com/DietrichGebert/ponytail") || !strings.Contains(stdout, "stop ponytail") {
			t.Fatalf("help: status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		status, stdout, stderr = executeCLI(t, binary, t.TempDir(), nil, "skill", "install", "--help")
		if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne skill install <codex|claude|antigravity>") ||
			!strings.Contains(stdout, "cerne skill install <codex|claude|antigravity> <cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish|ponytail> [--global]") {
			t.Fatalf("install help: status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		status, stdout, stderr = executeCLI(t, binary, t.TempDir(), nil, "--lang", "pt-BR", "skill", "--help")
		if status != 0 || stderr != "" || !strings.Contains(stdout, "ponytail 5.4.0 (MIT)") || !strings.Contains(stdout, "todos os seus projetos") || !strings.Contains(stdout, "só neste projeto") || !strings.Contains(stdout, "stop ponytail") {
			t.Fatalf("Portuguese help: status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
	})

	t.Run("default installs all supported skills", func(t *testing.T) {
		for _, agent := range []string{"codex", "claude", "antigravity"} {
			home := t.TempDir()
			// Without Git the third-party skill cannot be downloaded, so this never uses the network.
			env := replaceEnvironment(skillHomeEnvironment(home), "PATH", t.TempDir())
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), env, "skill", "install", agent, "--global")
			warning := "warning: repo-polish was not installed: Git was not found in PATH\n" +
				"correction: install Git and run the command again\nretry: cerne skill install " + agent + " repo-polish --global\n"
			warning += "warning: ponytail was not installed: Git was not found in PATH\n" +
				"correction: install Git and run the command again\nretry: cerne skill install " + agent + " ponytail --global\n"
			if status != 0 || stderr != warning || strings.Contains(stdout, "repo-polish") || strings.Contains(stdout, "ponytail") || !strings.Contains(stdout, "Agent: "+agent+"\n") || !strings.Contains(stdout, "Version: 0.5.3\n") {
				t.Fatalf("%s: status=%d stdout=%q stderr=%q", agent, status, stdout, stderr)
			}
			root := map[string]string{"codex": ".codex", "claude": ".claude", "antigravity": ".gemini"}[agent]
			want := []string{"cerne-git-workflow"}
			if agent != "antigravity" {
				want = append([]string{"cerne-context", "cerne-product-discovery"}, want...)
			}
			for _, skill := range want {
				target := filepath.Join(home, root, "skills", skill)
				if agent == "antigravity" {
					target = filepath.Join(home, root, "config", "skills", skill)
				}
				if !strings.Contains(stdout, "Installed skill: "+skill+"\n") || !strings.Contains(stdout, "Destination: "+target+"\n") {
					t.Fatalf("%s/%s não apareceu no output: %q", agent, skill, stdout)
				}
				if !strings.Contains(readTestFile(t, filepath.Join(target, "SKILL.md")), "name: "+skill) {
					t.Fatalf("%s/%s skill não instalada", agent, skill)
				}
			}
		}
	})

	t.Run("named third-party skill", func(t *testing.T) {
		home := t.TempDir()
		env := replaceEnvironment(skillHomeEnvironment(home), "PATH", t.TempDir())
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), env, "skill", "install", "claude", "repo-polish", "--global")
		if status != 1 || stdout != "" || stderr != "error: Git was not found in PATH\ncorrection: install Git and run the command again\n" {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		target := filepath.Join(home, ".claude", "skills", "repo-polish")
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			t.Fatalf("partial destination: %v", err)
		}
		// The user's own copy survives the batch install, which still succeeds.
		writeTestFile(t, filepath.Join(target, "SKILL.md"), "mine\n")
		status, stdout, stderr = executeCLI(t, binary, t.TempDir(), env, "skill", "install", "claude", "--global")
		if status != 0 || !strings.Contains(stdout, "Installed skill: cerne-git-workflow\n") ||
			!strings.HasPrefix(stderr, "warning: repo-polish was not installed: the existing destination is not managed by Cerne\n") {
			t.Fatalf("batch: status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		if got := readTestFile(t, filepath.Join(target, "SKILL.md")); got != "mine\n" {
			t.Fatalf("user content changed: %q", got)
		}
	})

	t.Run("named ponytail without Git", func(t *testing.T) {
		home := t.TempDir()
		env := replaceEnvironment(skillHomeEnvironment(home), "PATH", t.TempDir())
		status, stdout, stderr := executeCLI(t, binary, t.TempDir(), env, "skill", "install", "codex", "ponytail", "--global")
		if status != 1 || stdout != "" || stderr != "error: Git was not found in PATH\ncorrection: install Git and run the command again\n" {
			t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
	})

	t.Run("existing third-party copy", func(t *testing.T) {
		skill := func(version string) string {
			return "---\nname: repo-polish\nmetadata:\n  version: \"" + version + "\"\n---\n"
		}
		for agent, folder := range map[string]string{"claude": ".claude", "codex": ".agents", "antigravity": ".agents"} {
			home := t.TempDir()
			env := replaceEnvironment(skillHomeEnvironment(home), "PATH", t.TempDir())
			target := filepath.Join(home, folder, "skills", "repo-polish")
			writeTestFile(t, filepath.Join(target, "SKILL.md"), skill("99.0.0"))
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), env, "skill", "install", agent, "--global")
			if want := "Skill already available: repo-polish\nAgent: " + agent + "\nVersion: 99.0.0\nDestination: " + target +
				"\nNot installed by Cerne: this copy is used as is, and Cerne does not verify or update it\n"; status != 0 || !strings.Contains(stderr, "warning: ponytail was not installed: Git was not found in PATH\n") || !strings.HasSuffix(stdout, want) {
				t.Fatalf("%s available: status=%d stdout=%q stderr=%q", agent, status, stdout, stderr)
			}

			writeTestFile(t, filepath.Join(target, "SKILL.md"), skill("0.0.1"))
			status, _, stderr = executeCLI(t, binary, t.TempDir(), env, "skill", "install", agent, "--global")
			if status != 0 || !strings.HasPrefix(stderr, "warning: repo-polish was not installed: the existing copy has version 0.0.1, older than ") || !strings.Contains(stderr, target+"\ncorrection: ") {
				t.Fatalf("%s outdated batch: status=%d stderr=%q", agent, status, stderr)
			}
			status, stdout, stderr = executeCLI(t, binary, t.TempDir(), env, "skill", "install", agent, "repo-polish", "--global")
			if status != 1 || stdout != "" || !strings.HasPrefix(stderr, "error: the existing copy has version 0.0.1, older than ") {
				t.Fatalf("%s outdated by name: status=%d stdout=%q stderr=%q", agent, status, stdout, stderr)
			}
		}
	})

	t.Run("named product discovery skill", func(t *testing.T) {
		for _, agent := range []string{"codex", "claude"} {
			home := t.TempDir()
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), skillHomeEnvironment(home), "skill", "install", agent, "cerne-product-discovery", "--global")
			target := filepath.Join(home, map[string]string{"codex": ".codex", "claude": ".claude"}[agent], "skills", "cerne-product-discovery")
			if status != 0 || stderr != "" || !strings.Contains(stdout, "Installed skill: cerne-product-discovery\n") ||
				!strings.Contains(stdout, "Agent: "+agent+"\n") || !strings.Contains(stdout, "Destination: "+target+"\n") {
				t.Fatalf("%s: status=%d stdout=%q stderr=%q", agent, status, stdout, stderr)
			}
			if !strings.Contains(readTestFile(t, filepath.Join(target, "SKILL.md")), "name: cerne-product-discovery") {
				t.Fatalf("%s product discovery skill not installed", agent)
			}
		}
	})

	t.Run("named git workflow skill", func(t *testing.T) {
		for _, agent := range []string{"codex", "claude", "antigravity"} {
			home := t.TempDir()
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), skillHomeEnvironment(home), "skill", "install", agent, "cerne-git-workflow", "--global")
			target := filepath.Join(home, map[string]string{
				"codex":       ".codex",
				"claude":      ".claude",
				"antigravity": ".gemini",
			}[agent], "skills", "cerne-git-workflow")
			if agent == "antigravity" {
				target = filepath.Join(home, ".gemini", "config", "skills", "cerne-git-workflow")
			}
			if status != 0 || stderr != "" || !strings.Contains(stdout, "Installed skill: cerne-git-workflow\n") ||
				!strings.Contains(stdout, "Agent: "+agent+"\n") || !strings.Contains(stdout, "Destination: "+target+"\n") {
				t.Fatalf("%s: status=%d stdout=%q stderr=%q", agent, status, stdout, stderr)
			}
			if !strings.Contains(readTestFile(t, filepath.Join(target, "SKILL.md")), "name: cerne-git-workflow") {
				t.Fatalf("%s git workflow skill não instalada", agent)
			}
		}
	})

	t.Run("invalid usage", func(t *testing.T) {
		for _, args := range [][]string{
			{"skill", "install"},
			{"skill", "install", "generic"},
			{"skill", "install", "Codex"},
			{"skill", "install", "codex", "extra"},
			{"skill", "install", "antigravity", "cerne-context"},
			{"skill", "install", "gemini"},
			{"skill", "install", "antigravity", "cerne-product-discovery"},
			{"skill", "install", "codex", "Cerne-Git-Workflow"},
			{"skill", "install", "codex", "--global", "--global"},
			{"skill", "install", "codex", "--unknown"},
		} {
			home := t.TempDir()
			status, stdout, stderr := executeCLI(t, binary, t.TempDir(), skillHomeEnvironment(home), args...)
			if status != 2 || stdout != "" || stderr != "error: invalid argument\nusage: cerne skill install <codex|claude|antigravity> [cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish|ponytail] [--global]\n" {
				t.Fatalf("%v: status=%d stdout=%q stderr=%q", args, status, stdout, stderr)
			}
			if _, err := os.Stat(filepath.Join(home, ".cerne", "audit")); !os.IsNotExist(err) {
				t.Fatalf("%v criou audit em uso inválido: %v", args, err)
			}
		}
	})
}

func TestSkillWorkspaceDefaultAndGlobalFlag(t *testing.T) {
	binary := buildCLI(t)
	for _, agent := range []string{"claude", "codex", "antigravity"} {
		t.Run(agent, func(t *testing.T) {
			home, root := t.TempDir(), t.TempDir()
			env := skillHomeEnvironment(home)
			writeTestFile(t, filepath.Join(root, "knowledge", "cerne.json"), `{"version":0}`)
			nested := filepath.Join(root, "source", "nested")
			if err := os.MkdirAll(nested, 0o755); err != nil {
				t.Fatal(err)
			}
			status, out, stderr := executeCLI(t, binary, nested, env, "skill", "install", agent, "cerne-git-workflow")
			if status != 0 || stderr != "" || !strings.Contains(out, "Installed skill") {
				t.Fatalf("workspace: %d %q %q", status, out, stderr)
			}
			folder := ".agents"
			if agent == "claude" {
				folder = ".claude"
			}
			if _, err := os.Stat(filepath.Join(root, folder, "skills", "cerne-git-workflow", "SKILL.md")); err != nil {
				t.Fatal(err)
			}
			for _, folder := range []string{".claude", ".codex", ".gemini", ".agents"} {
				if _, err := os.Lstat(filepath.Join(home, folder)); !os.IsNotExist(err) {
					t.Fatalf("home folder changed: %s", folder)
				}
			}
			auditDir := filepath.Join(home, ".cerne", "audit")
			before, err := os.ReadDir(auditDir)
			if err != nil {
				t.Fatal(err)
			}
			status, _, stderr = executeCLI(t, binary, t.TempDir(), env, "skill", "install", agent, "cerne-git-workflow")
			if status != 1 || !strings.Contains(stderr, "--global") {
				t.Fatalf("outside: %d %q", status, stderr)
			}
			after, err := os.ReadDir(auditDir)
			if err != nil || len(after) != len(before) {
				t.Fatalf("outside changed audit: %d -> %d, %v", len(before), len(after), err)
			}
			status, _, stderr = executeCLI(t, binary, t.TempDir(), env, "skill", "install", "--global", agent, "cerne-git-workflow")
			if status != 0 || stderr != "" {
				t.Fatalf("global: %d %q", status, stderr)
			}
		})
	}
}

func TestSkillWorkspacePortfolioContinuesAfterBlockedOfficial(t *testing.T) {
	binary := buildCLI(t)
	home, root := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(root, "knowledge", "cerne.json"), `{"version":0}`)
	writeTestFile(t, filepath.Join(home, ".codex", "skills", "cerne-context", "SKILL.md"), "unrecognized\n")
	env := replaceEnvironment(skillHomeEnvironment(home), "PATH", t.TempDir())
	status, out, stderr := executeCLI(t, binary, root, env, "skill", "install", "codex")
	if status != 1 || !strings.Contains(stderr, "unrecognized machine skill") || !strings.Contains(out, "Installed skill: cerne-git-workflow") || !strings.Contains(stderr, "warning: repo-polish") {
		t.Fatalf("portfolio: %d %q %q", status, out, stderr)
	}
}

func TestSkillWorkspaceRequiredPortuguese(t *testing.T) {
	binary := buildCLI(t)
	home := t.TempDir()
	status, out, stderr := executeCLI(t, binary, t.TempDir(), skillHomeEnvironment(home), "--lang", "pt-BR", "skill", "install", "claude", "cerne-context")
	if status != 1 || out != "" || !strings.Contains(stderr, "entre em um workspace") || !strings.Contains(stderr, "--global") {
		t.Fatalf("Portuguese: %d %q %q", status, out, stderr)
	}
	if _, err := os.Lstat(filepath.Join(home, ".cerne", "audit")); !os.IsNotExist(err) {
		t.Fatalf("outside created audit: %v", err)
	}
}

func TestWorkspaceCommandsDoNotInstallGlobalSkills(t *testing.T) {
	binary := buildCLI(t)

	t.Run("init and workflow setup", func(t *testing.T) {
		parent, home := t.TempDir(), t.TempDir()
		tools := buildWorkflowTools(t, "speckit", false)
		env := skillHomeEnvironment(home)
		env = replaceEnvironment(env, "PATH", tools)
		status, stdout, stderr := executeCLI(t, binary, parent, env, "init", "app", "--workflow", "speckit", "--runtime", "codex")
		if status != 0 || stderr != "" || !strings.Contains(stdout, "Discovery: ready") {
			t.Fatalf("init: status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		assertNoGlobalSkills(t, home)

		status, stdout, stderr = executeCLI(t, binary, filepath.Join(parent, "app"), env, "workflow", "setup", "--runtime", "claude")
		if status != 0 || stderr != "" || !strings.Contains(stdout, "Discovery: ready") {
			t.Fatalf("workflow setup: status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		assertNoGlobalSkills(t, home)
	})

	t.Run("restore", func(t *testing.T) {
		parent, home := t.TempDir(), t.TempDir()
		knowledge := createRestoreGitRepository(t, map[string]string{
			"cerne.json":       `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true}]}`,
			"product/.gitkeep": "", "specs/.gitkeep": "", "decisions/.gitkeep": "",
			"policies/.gitkeep": "", "runs/.gitkeep": "",
		})
		source := createRestoreGitRepository(t, map[string]string{"README.md": "source\n"})
		status, stdout, stderr := executeCLI(t, binary, parent, skillHomeEnvironment(home), "restore", knowledge, "--source", source)
		if status != 0 || stderr != "" || !strings.Contains(stdout, "Linked source:") {
			t.Fatalf("restore: status=%d stdout=%q stderr=%q", status, stdout, stderr)
		}
		assertNoGlobalSkills(t, home)
	})
}
