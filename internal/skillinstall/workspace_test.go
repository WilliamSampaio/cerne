package skillinstall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceInstallSharedAndHomeUntouched(t *testing.T) {
	for _, agent := range []string{"claude", "codex", "antigravity"} {
		t.Run(agent, func(t *testing.T) {
			home, root := t.TempDir(), t.TempDir()
			pkg := packageFixture(t, "1.0.0")
			first, err := Install(agent, Options{HomeDir: home, WorkspaceRoot: root, PackageDir: pkg, Skill: GitWorkflowSkill})
			if err != nil || first.Outcome != "installed" {
				t.Fatalf("install: %+v %v", first, err)
			}
			want, _ := WorkspacePath(root, agent, GitWorkflowSkill)
			if first.Destination != want {
				t.Fatalf("destination = %s", first.Destination)
			}
			other := agent
			if agent == "codex" {
				other = "antigravity"
			} else if agent == "antigravity" {
				other = "codex"
			}
			if other != agent {
				again, err := Install(other, Options{HomeDir: home, WorkspaceRoot: root, PackageDir: pkg, Skill: GitWorkflowSkill})
				if err != nil || again.Outcome != "already" {
					t.Fatalf("shared: %+v %v", again, err)
				}
				upgraded, err := Install(other, Options{HomeDir: home, WorkspaceRoot: root, PackageDir: packageFixture(t, "2.0.0"), Skill: GitWorkflowSkill})
				if err != nil || upgraded.Outcome != "upgraded" {
					t.Fatalf("shared upgrade: %+v %v", upgraded, err)
				}
			}
			for _, folder := range []string{".claude", ".codex", ".gemini", ".agents"} {
				if _, err := os.Lstat(filepath.Join(home, folder)); !os.IsNotExist(err) {
					t.Fatalf("agent home changed: %s: %v", folder, err)
				}
			}
		})
	}
}

func TestWorkspaceInstallMachineDecisions(t *testing.T) {
	for _, agent := range []string{"claude", "codex", "antigravity"} {
		t.Run(agent, func(t *testing.T) {
			home, root := t.TempDir(), t.TempDir()
			machine, err := Install(agent, Options{HomeDir: home, Skill: GitWorkflowSkill, PackageDir: packageFixture(t, "1.0.0")})
			if err != nil {
				t.Fatal(err)
			}
			want := WorkspacePathForTest(t, root, agent, GitWorkflowSkill)
			used, err := Install(agent, Options{HomeDir: home, WorkspaceRoot: root, Skill: GitWorkflowSkill, PackageDir: packageFixture(t, "1.0.0")})
			if err != nil || used.Outcome != "machine" {
				t.Fatalf("machine use: %+v %v", used, err)
			}
			if _, err := os.Lstat(want); !os.IsNotExist(err) {
				t.Fatalf("workspace copy created: %v", err)
			}
			markerPath := filepath.Join(machine.Destination, ".cerne-install.json")
			markerData, err := os.ReadFile(markerPath)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(markerPath, []byte(strings.Replace(string(markerData), "1.0.0", "0.1.0", 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err = Install(agent, Options{HomeDir: home, WorkspaceRoot: root, Skill: GitWorkflowSkill, PackageDir: packageFixture(t, "1.0.0")})
			if err == nil || !strings.Contains(err.Error(), "antiga") {
				t.Fatalf("outdated: %v", err)
			}
			if err := os.WriteFile(filepath.Join(machine.Destination, ".cerne-install.json"), []byte("broken"), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err = Install(agent, Options{HomeDir: home, WorkspaceRoot: root, Skill: GitWorkflowSkill, PackageDir: packageFixture(t, "1.0.0")})
			if err == nil || !strings.Contains(err.Error(), "reconhecida") {
				t.Fatalf("conflict: %v", err)
			}
		})
	}
}

func WorkspacePathForTest(t *testing.T, root, agent, skill string) string {
	t.Helper()
	path, err := WorkspacePath(root, agent, skill)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOffersOnlyIntactCopiesTheAgentDoesNotLoad(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	installed, err := Install("claude", Options{HomeDir: home, WorkspaceRoot: root, Skill: GitWorkflowSkill})
	if err != nil {
		t.Fatal(err)
	}
	offers := Offers(home, root, "codex")
	if len(offers) != 1 || offers[0].Name != GitWorkflowSkill || offers[0].Description == "" || offers[0].Path != filepath.Join(installed.Destination, "SKILL.md") {
		t.Fatalf("offers = %+v", offers)
	}
	if err := os.WriteFile(offers[0].Path, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Offers(home, root, "codex"); len(got) != 0 {
		t.Fatalf("tampered offered: %+v", got)
	}
	if _, err := Install("codex", Options{HomeDir: home, Skill: GitWorkflowSkill}); err != nil {
		t.Fatal(err)
	}
	if got := Offers(home, root, "codex"); len(got) != 0 {
		t.Fatalf("machine-loaded offered: %+v", got)
	}
}

func TestOffersOtherAgentsMachineCopyAndDeclaredRuntime(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	installed, err := Install("claude", Options{HomeDir: home, Skill: GitWorkflowSkill})
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"codex", "custom-runtime"} {
		offers := Offers(home, root, agent)
		if len(offers) != 1 || offers[0].Path != filepath.Join(installed.Destination, "SKILL.md") || len(offers[0].Files) == 0 {
			t.Fatalf("%s offers = %+v", agent, offers)
		}
	}
	if got := Offers(home, root, "claude"); len(got) != 0 {
		t.Fatalf("own machine copy offered: %+v", got)
	}
}

func TestInspectAtSharedWorkspaceAndMachine(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	if state, err := InspectAt(home, root, "codex", GitWorkflowSkill); err != nil || state != SkillAbsent {
		t.Fatalf("absent: %s %v", state, err)
	}
	if _, err := Install("codex", Options{HomeDir: home, WorkspaceRoot: root, Skill: GitWorkflowSkill}); err != nil {
		t.Fatal(err)
	}
	if state, err := InspectAt(home, root, "antigravity", GitWorkflowSkill); err != nil || state != SkillCurrent {
		t.Fatalf("shared: %s %v", state, err)
	}
	if state, err := InspectAt(home, "", "codex", GitWorkflowSkill); err != nil || state != SkillAbsent {
		t.Fatalf("machine: %s %v", state, err)
	}
}

func TestInspectAtNewerManagedWorkspaceCopyIsCurrent(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	result, err := Install("claude", Options{HomeDir: home, WorkspaceRoot: root, Skill: GitWorkflowSkill, PackageDir: packageFixture(t, "99.0.0")})
	if err != nil {
		t.Fatal(err)
	}
	if state, err := InspectAt(home, root, "claude", GitWorkflowSkill); err != nil || state != SkillCurrent {
		t.Fatalf("newer: %s %v", state, err)
	}
	if again, err := Install("claude", Options{HomeDir: home, WorkspaceRoot: root, Skill: GitWorkflowSkill}); err != nil || again.Outcome != "already" || again.Version != "99.0.0" {
		t.Fatalf("downgraded: %+v %v", again, err)
	}
	if readText(t, filepath.Join(result.Destination, "SKILL.md")) != "# Git\n" {
		t.Fatal("newer content changed")
	}
}

func TestWorkspaceInstallRejectsSymbolicLinkDestination(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	path := WorkspacePathForTest(t, root, "claude", GitWorkflowSkill)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := Install("claude", Options{HomeDir: home, WorkspaceRoot: root, Skill: GitWorkflowSkill}); err == nil {
		t.Fatal("symlink accepted")
	}
	if _, err := os.Lstat(filepath.Join(outside, "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("outside changed: %v", err)
	}
}

func TestWorkspaceInstallDeclaringMachineCopy(t *testing.T) {
	for _, agent := range []string{"claude", "codex", "antigravity"} {
		t.Run(agent, func(t *testing.T) {
			home, root := t.TempDir(), t.TempDir()
			machine, err := TargetPath(home, agent, GitWorkflowSkill)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(machine, 0o755); err != nil {
				t.Fatal(err)
			}
			write := func(version string) {
				t.Helper()
				data := "---\nname: " + GitWorkflowSkill + "\nmetadata:\n  version: \"" + version + "\"\n---\n"
				if err := os.WriteFile(filepath.Join(machine, "SKILL.md"), []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write("99.0.0")
			result, err := Install(agent, Options{HomeDir: home, WorkspaceRoot: root, Skill: GitWorkflowSkill})
			if err != nil || result.Outcome != "machine" {
				t.Fatalf("newer: %+v %v", result, err)
			}
			write("0.0.1")
			if _, err := Install(agent, Options{HomeDir: home, WorkspaceRoot: root, Skill: GitWorkflowSkill}); err == nil || !strings.Contains(err.Error(), "antiga") {
				t.Fatalf("older: %v", err)
			}
			if _, err := os.Lstat(WorkspacePathForTest(t, root, agent, GitWorkflowSkill)); !os.IsNotExist(err) {
				t.Fatalf("workspace copy created: %v", err)
			}
		})
	}
}
