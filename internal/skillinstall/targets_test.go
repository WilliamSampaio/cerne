package skillinstall

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTargetPathSupportsAgentsAndSkills(t *testing.T) {
	home := t.TempDir()
	tests := map[string]bool{"codex": true, "claude": true, "generic": false, "Codex": false, "": false}
	for agent, ok := range tests {
		target, err := TargetPath(home, agent)
		if ok && (err != nil || target == "") {
			t.Fatalf("%s: target=%q err=%v", agent, target, err)
		}
		if !ok && err == nil {
			t.Fatalf("%s should be rejected", agent)
		}
	}
	codex, _ := TargetPath(home, "codex")
	if codex != filepath.Join(home, ".codex", "skills", SkillName) {
		t.Fatalf("codex target = %q", codex)
	}
	repoPolish, err := TargetPath(home, "antigravity", RepoPolishSkill)
	if err != nil {
		t.Fatal(err)
	}
	if repoPolish != filepath.Join(home, ".gemini", "config", "skills", RepoPolishSkill) {
		t.Fatalf("antigravity target = %q", repoPolish)
	}
	for _, args := range []struct {
		agent string
		skill string
	}{
		{"antigravity", SkillName},
		{"antigravity", "cerne-product-discovery"},
		{"claude", "cerne-git-workflow"},
		{"gemini", RepoPolishSkill},
		{"codex", "unknown"},
		{"codex", "Cerne-Git-Workflow"},
		{"codex", "../cerne-git-workflow"},
	} {
		if _, err := TargetPath(home, args.agent, args.skill); err == nil {
			t.Fatalf("TargetPath(%q, %q) should fail", args.agent, args.skill)
		}
	}
}

func TestSupportedSkillsByAgent(t *testing.T) {
	for agent, want := range map[string][]string{
		"codex":       {SkillName, RepoPolishSkill, PonytailSkill},
		"claude":      {SkillName, RepoPolishSkill, PonytailSkill},
		"antigravity": {RepoPolishSkill, PonytailSkill},
	} {
		got := SupportedSkills(agent)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s skills = %v, want %v", agent, got, want)
		}
	}
	if SupportedSkills("unknown") != nil {
		t.Fatal("unknown agent should have no supported skills")
	}
}
