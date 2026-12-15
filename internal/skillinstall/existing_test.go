package skillinstall

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAtLeast(t *testing.T) {
	for _, test := range []struct {
		version string
		want    bool
	}{
		{"1.9.0", true}, {"1.9.0+build", true}, {"1.9.1", true}, {"1.10.0", true}, {"2.0.0-beta", true}, {"10.0.0", true},
		{"1.8.9", false}, {"0.10.0", false}, {"1.9.0-rc.1", false},
	} {
		if got := atLeast(test.version, "1.9.0"); got != test.want {
			t.Errorf("atLeast(%q) = %v", test.version, got)
		}
	}
}

func TestSkillIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "SKILL.md")
	for _, test := range []struct{ text, name, version string }{
		{"---\nname: x\nversion: \"9.9.9\"\nmetadata:\n  author: a\n  version: \"1.2.3\"\n---\nversion: 0.0.1\n", "x", "1.2.3"},
		{"---\r\nname: 'x'\r\nmetadata:\r\n  version: 1.2.3 # note\r\n---\r\n", "x", "1.2.3"},
		{"---\nname: x\n---\nmetadata:\n  version: 1.2.3\n", "x", ""},
		{"---\nname: x\nmetadata:\n  version: 1.2.3\n", "", ""},
		{"name: x\n", "", ""},
		{"", "", ""},
	} {
		writeFile(t, path, test.text)
		if name, version := skillIdentity(path); name != test.name || version != test.version {
			t.Errorf("%q = %q, %q", test.text, name, version)
		}
	}
}

func TestInstallUsesExistingThirdPartyCopy(t *testing.T) {
	pinned := thirdPartySkills[RepoPolishSkill].Version
	skill := func(name, version string) string {
		return "---\nname: " + name + "\nmetadata:\n  version: \"" + version + "\"\n---\n"
	}
	downloaded := errors.New("downloaded")
	for name, test := range map[string]struct {
		agent, folder, text string
		code                string // empty: the copy is used
	}{
		"same version":                    {"claude", ".claude", skill(RepoPolishSkill, pinned), ""},
		"newer shared copy":               {"codex", ".agents", skill(RepoPolishSkill, "99.0.0"), ""},
		"older copy":                      {"claude", ".claude", skill(RepoPolishSkill, "0.0.1"), "existing-outdated"},
		"older shared copy":               {"antigravity", ".agents", skill(RepoPolishSkill, "0.0.1"), "existing-outdated"},
		"shared copy without version":     {"codex", ".agents", "---\nname: repo-polish\n---\n", "unknown-destination"},
		"other skill in destination":      {"claude", ".claude", skill("other", "99.0.0"), "unknown-destination"},
		"shared folder the agent ignores": {"claude", ".agents", skill(RepoPolishSkill, "99.0.0"), "origin-unavailable"},
		"other skill in shared folder":    {"codex", ".agents", skill("other", "99.0.0"), "origin-unavailable"},
		"old antigravity folder ignored":  {"antigravity", ".gemini", skill(RepoPolishSkill, "99.0.0"), "origin-unavailable"},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, test.folder, "skills", RepoPolishSkill)
			writeFile(t, filepath.Join(path, "SKILL.md"), test.text)
			result, err := Install(test.agent, Options{HomeDir: home, Skill: RepoPolishSkill, Fetch: func(string, string, string) error { return downloaded }})
			var f Failure
			if test.code != "" && (!errors.As(err, &f) || f.Code != test.code) || test.code == "" && (err != nil || result.Outcome != "available" || result.Destination != path) {
				t.Fatalf("result = %#v, %v", result, err)
			}
			if readText(t, filepath.Join(path, "SKILL.md")) != test.text {
				t.Fatal("the user's copy changed")
			}
			if test.code == "" {
				var record auditRecord
				if err := json.Unmarshal([]byte(readText(t, result.AuditPath)), &record); err != nil {
					t.Fatal(err)
				}
				if !record.Existing || record.Destination != path || record.Origin != "" || record.Revision != "" || record.PackageVersion != result.Version {
					t.Fatalf("audit = %#v", record)
				}
			}
		})
	}
}

func TestInstallFollowsLinkToExistingCopy(t *testing.T) {
	home := t.TempDir()
	shared := filepath.Join(home, ".agents", "skills", RepoPolishSkill)
	writeFile(t, filepath.Join(shared, "SKILL.md"), "---\nname: repo-polish\nmetadata:\n  version: 99.0.0\n---\n")
	link := filepath.Join(home, ".claude", "skills", RepoPolishSkill)
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shared, link); err != nil {
		t.Skip("symbolic links are unavailable")
	}
	result, err := Install("claude", Options{HomeDir: home, Skill: RepoPolishSkill})
	if err != nil || result.Outcome != "available" || result.Version != "99.0.0" {
		t.Fatalf("result = %#v, %v", result, err)
	}
}
