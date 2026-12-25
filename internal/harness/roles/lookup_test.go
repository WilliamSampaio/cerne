package roles

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeRole(t *testing.T, dir, name, text string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".md")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadPrefersProjectThenUserThenBuiltin(t *testing.T) {
	project, user := t.TempDir(), t.TempDir()
	writeRole(t, filepath.Join(project, ".cerne", "roles"), "reviewer", "---\ndescription: project reviewer\n---\nproject body")
	writeRole(t, user, "reviewer", "---\ndescription: user reviewer\naccess: write\n---\nuser body")
	writeRole(t, user, "explorer", "---\ndescription: user explorer\n---\nuser explorer body")
	set := Load(project, user)
	reviewer, _ := set.Find("reviewer")
	explorer, _ := set.Find("explorer")
	assistant, _ := set.Find("assistant")
	if reviewer.Origin != "project" || reviewer.Access != "read" || reviewer.Instructions != "project body" {
		t.Fatalf("reviewer=%+v", reviewer) // no merge: the user's access: write does not leak in
	}
	if explorer.Origin != "user" || assistant.Origin != "builtin" {
		t.Fatalf("explorer=%s assistant=%s", explorer.Origin, assistant.Origin)
	}
}

func TestLoadReportsInvalidRolesAndKeepsValidOnes(t *testing.T) {
	project := t.TempDir()
	dir := filepath.Join(project, ".cerne", "roles")
	bad := writeRole(t, dir, "bad", "---\ndescription: x\ncolor: red\n---\nx")
	writeRole(t, dir, "todo", "---\ndescription: Lists TODO comments.\n---\nFind TODOs.")
	set := Load(project, "")
	if _, ok := set.Find("todo"); !ok {
		t.Fatal("valid role missing")
	}
	if len(set.Invalid) != 1 || set.Invalid[0].Path != bad || set.Invalid[0].Code != "role-key-unknown" {
		t.Fatalf("invalid=%+v", set.Invalid)
	}
}

func TestLoadRefusesLinksOutsideTheOrigin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	project, outside := t.TempDir(), t.TempDir()
	target := writeRole(t, outside, "evil", "---\ndescription: x\n---\nx")
	dir := filepath.Join(project, ".cerne", "roles")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "evil.md")); err != nil {
		t.Fatal(err)
	}
	set := Load(project, "")
	if _, ok := set.Find("evil"); ok || len(set.Invalid) != 1 || set.Invalid[0].Code != "role-outside-origin" {
		t.Fatalf("set=%+v", set)
	}
}

func TestBuiltinRolesMatchTheSpec(t *testing.T) {
	want := map[string][2]string{"assistant": {"write", "default"}, "explorer": {"read", "small"}, "reviewer": {"run", "default"}, "planner": {"read", "large"}}
	set := Load("", "")
	for name, levels := range want {
		role, ok := set.Find(name)
		if !ok || role.Origin != "builtin" || role.Access != levels[0] || role.Model != levels[1] {
			t.Errorf("%s=%+v", name, role)
		}
	}
}
