package teams

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeTeam(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadPrefersProjectThenUserThenBuiltin(t *testing.T) {
	project, user := t.TempDir(), t.TempDir()
	writeTeam(t, filepath.Join(project, ".cerne", "teams"), "implement-review", "description: Project version.\ncapabilities: [implementation]\ncoordination: single\nroles: [assistant]\n")
	writeTeam(t, user, "answer", "description: User answer.\ncapabilities: [research]\ncoordination: single\nroles: [explorer]\n")
	writeTeam(t, user, "bad", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [nobody]\n")
	set := Load(project, user, exists)
	ir, _ := set.Find("implement-review")
	answer, _ := set.Find("answer")
	if ir.Origin != "project" || ir.Coordination != "single" || answer.Origin != "user" {
		t.Fatalf("implement-review=%+v answer=%+v", ir, answer)
	}
	if invalid, ok := set.Rejected("bad"); !ok || invalid.Code != "team-role-unknown" {
		t.Fatalf("invalid=%+v", set.Invalid)
	}
}

func TestBuiltinTeamIsValid(t *testing.T) {
	team, ok := Load("", "", exists).Find("implement-review")
	if !ok || team.Origin != "builtin" || team.Coordination != "script" || len(team.Steps) != 2 || team.Steps[1].Role != "reviewer" {
		t.Fatalf("%+v", team)
	}
	if _, err := Parse("implement-review", mustBuiltin(t), exists); err != nil {
		t.Fatal(err)
	}
}

func TestBuiltinSingleTeamsCoverTheGenericFlow(t *testing.T) {
	set := Load("", "", exists)
	for name, want := range map[string][2]string{"explore": {"research", "explorer"}, "plan": {"planning", "planner"}, "review": {"review", "reviewer"}} {
		team, ok := set.Find(name)
		if !ok || team.Coordination != "single" || len(team.Capabilities) != 1 || team.Capabilities[0] != want[0] || team.Roles[0] != want[1] {
			t.Errorf("%s=%+v", name, team)
		}
	}
}

func mustBuiltin(t *testing.T) []byte {
	data, err := builtin.ReadFile("builtin/implement-review.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestLoadRefusesTeamLinksOutsideTheOrigin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	project, outside := t.TempDir(), t.TempDir()
	writeTeam(t, outside, "evil", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [explorer]\n")
	dir := filepath.Join(project, ".cerne", "teams")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "evil.yaml"), filepath.Join(dir, "evil.yaml")); err != nil {
		t.Fatal(err)
	}
	if invalid, ok := Load(project, "", exists).Rejected("evil"); !ok || invalid.Code != "team-outside-origin" {
		t.Fatalf("invalid=%+v", invalid)
	}
}
