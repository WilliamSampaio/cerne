package skillinstall

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInspectOfficialSkillStatesWithoutAudit(t *testing.T) {
	home := t.TempDir()
	check := func(want SkillState) {
		t.Helper()
		got, err := InspectAt(home, "", "codex", SkillName)
		if err != nil || got != want {
			t.Fatalf("state=%q, want %q, error=%v", got, want, err)
		}
	}
	check(SkillAbsent)
	if _, err := os.Stat(filepath.Join(home, ".cerne")); !os.IsNotExist(err) {
		t.Fatalf("inspection created an audit: %v", err)
	}
	result, err := Install("codex", Options{HomeDir: home})
	if err != nil {
		t.Fatal(err)
	}
	check(SkillCurrent)
	if err := os.WriteFile(filepath.Join(result.Destination, "SKILL.md"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	check(SkillOutdated)
	if err := os.WriteFile(filepath.Join(result.Destination, ".cerne-install.json"), []byte("invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(SkillUnmanaged)
}

func TestInspectThirdPartyUserCopyIsUnmanaged(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".agents", "skills", RepoPolishSkill)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte("---\nname: repo-polish\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := InspectAt(home, "", "codex", RepoPolishSkill)
	if err != nil || got != SkillUnmanaged {
		t.Fatalf("state=%q error=%v", got, err)
	}
}
