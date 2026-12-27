package skills

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, root, name, text string) string {
	t.Helper()
	dir := filepath.Join(root, ".agents", "skills", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "SKILL.md")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFindPrefersTheWorkingRoot(t *testing.T) {
	work, home := t.TempDir(), t.TempDir()
	local := writeSkill(t, work, "review", "---\nname: review\ndescription: Local review.\n---\nLocal body")
	writeSkill(t, home, "review", "---\nname: review\ndescription: Global review.\n---\nGlobal body")
	writeSkill(t, home, "deploy", "---\ndescription: Global deploy.\n---\nDeploy body")
	dirs := Dirs(work, home)
	skill, err := Find("review", dirs)
	if err != nil || skill.Path != local || skill.Description != "Local review." {
		t.Fatalf("%+v %v", skill, err)
	}
	if text, err := Read("deploy", dirs); err != nil || !strings.Contains(text, "Deploy body") {
		t.Fatalf("%q %v", text, err)
	}
	if _, err := Find("missing", dirs); err == nil {
		t.Fatal("missing skill found")
	}
}

func TestFindRefusesLargeFilesAndEscapes(t *testing.T) {
	work := t.TempDir()
	writeSkill(t, work, "big", "---\ndescription: big\n---\n"+strings.Repeat("x", 256<<10))
	if _, err := Find("big", Dirs(work, "")); err == nil {
		t.Fatal("large skill accepted")
	}
	if _, err := Find("../big", Dirs(work, "")); err == nil {
		t.Fatal("path name accepted")
	}
	if runtime.GOOS == "windows" {
		return
	}
	outside := writeSkill(t, t.TempDir(), "evil", "---\ndescription: evil\n---\nx")
	dir := filepath.Join(work, ".agents", "skills", "evil")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := Find("evil", Dirs(work, "")); err == nil {
		t.Fatal("linked skill outside the folder accepted")
	}
}

func TestListKeepsTheFirstOfEachNameAndSkipsRefusedOnes(t *testing.T) {
	work, home := t.TempDir(), t.TempDir()
	writeSkill(t, work, "review", "---\ndescription: Local review.\n---\n")
	writeSkill(t, home, "review", "---\ndescription: Global review.\n---\n")
	writeSkill(t, home, "deploy", "---\ndescription: >\n  Deploy\n  safely.\nlicense: MIT\n---\n")
	writeSkill(t, home, "bad.name", "---\ndescription: Bad.\n---\n")
	writeSkill(t, home, "blank", "no header")
	list := List(Dirs(work, home))
	if len(list) != 3 || list[0].Description != "Local review." || list[1].Description != "Deploy safely." ||
		list[0].Origin(home) != "project" || list[1].Origin(home) != "user" || list[2].Origin(home) != "builtin" || list[2].Name != "ponytail" || list[2].Size != 3496 {
		t.Fatalf("%+v", list)
	}
}

// TestBuiltinIsTheLastPlace (spec 046, FR-002): project, then person, then built in; a refused one does not fall back.
func TestBuiltinIsTheLastPlace(t *testing.T) {
	work, home := t.TempDir(), t.TempDir()
	dirs := Dirs(work, home)
	want := func(text string) {
		t.Helper()
		if got, err := Read("ponytail", dirs); err != nil || !strings.Contains(got, text) {
			t.Fatalf("want %q, got %.80q %v", text, got, err)
		}
	}
	want("You are a lazy senior developer")
	writeSkill(t, home, "ponytail", "---\ndescription: Mine.\n---\nperson body")
	want("person body")
	writeSkill(t, work, "ponytail", "---\ndescription: Ours.\n---\nproject body")
	want("project body")
	writeSkill(t, work, "ponytail", "---\ndescription: big\n---\n"+strings.Repeat("x", 256<<10))
	if _, err := Find("ponytail", dirs); err == nil {
		t.Fatal("a refused skill fell back to the built-in one")
	}
}
