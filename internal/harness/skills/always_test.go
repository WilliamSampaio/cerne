package skills

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func activeNames(active []Active) []string {
	names := []string{}
	for _, skill := range active {
		names = append(names, skill.Name)
	}
	return names
}

func TestAlwaysKeepsThePersonsChoice(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".cerne", "agent", "skills.json")
	writeSkill(t, home, "demo", "---\r\ndescription: Demo.\r\n---\r\nDemo body\r\n")
	dirs := Dirs("", home)
	want := func(names ...string) []Active {
		t.Helper()
		active, problems := LoadActive(path, dirs)
		if len(problems) != 0 || !slices.Equal(activeNames(active), names) {
			t.Fatalf("active %v, want %v; %v", activeNames(active), names, problems)
		}
		return active
	}
	set := func(name string, on bool) {
		t.Helper()
		if err := SetAlways(path, name, on, dirs); err != nil {
			t.Fatal(err)
		}
	}
	want() // spec 046, FR-005: ponytail did not pass the measurement, so nothing is on by default
	set("ponytail", true)
	set("demo", true)
	set("ponytail", true)
	active := want("ponytail", "demo")
	if active[1].Text != "Demo body" || !strings.HasPrefix(active[0].Text, "# Ponytail") {
		t.Fatalf("the header went along: %.80q %.80q", active[0].Text, active[1].Text)
	}
	set("ponytail", false)
	want("demo")

	defaultAlways = []string{"ponytail"}
	t.Cleanup(func() { defaultAlways = nil })
	want("demo") // --never wins over a default
	set("ponytail", true)
	want("ponytail", "demo")

	if err := SetAlways(path, "missing", true, dirs); !errors.Is(err, ErrNotFound) {
		t.Fatalf("on: %v", err)
	}
	if err := SetAlways(path, "missing", false, dirs); !errors.Is(err, ErrNotFound) {
		t.Fatalf("off: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(home, ".agents")); err != nil {
		t.Fatal(err)
	}
	if active, problems := LoadActive(path, dirs); len(problems) != 1 || !slices.Equal(activeNames(active), []string{"ponytail"}) {
		t.Fatalf("missing skill: %v %v", activeNames(active), problems)
	}
	set("demo", false) // one that is gone can still be turned off
	want("ponytail")
}

func TestUnreadableChoiceIsReportedAndKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skills.json")
	for _, text := range []string{"{broken", `{"schema_version": 2, "always": ["ponytail"]}`} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if active, problems := LoadActive(path, nil); len(active) != 0 || len(problems) != 1 {
			t.Fatalf("%v %v", active, problems)
		}
		if err := SetAlways(path, "ponytail", true, nil); err == nil {
			t.Fatal("replaced a file it could not read")
		}
		if data, _ := os.ReadFile(path); string(data) != text {
			t.Fatalf("file changed: %s", data)
		}
	}
}
