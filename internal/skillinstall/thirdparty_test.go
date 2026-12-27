package skillinstall

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/skills"
)

func TestThirdPartyCatalogIsPinned(t *testing.T) {
	for name, entry := range thirdPartySkills {
		if !strings.HasPrefix(entry.Origin, "https://") || entry.License == "" || !validSemver(entry.Version) || unsafeRelative(entry.Path) || entry.LicensePath != "" && unsafeRelative(entry.LicensePath) || strings.Contains(entry.Version, "-") ||
			!regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(entry.Revision) || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(entry.Digest) {
			t.Fatalf("%s is not fully pinned: %#v", name, entry)
		}
	}
}

// TestEmbeddedPonytailIsThePinnedOne (spec 046, FR-001): the copy in the binary and the one cerne skill install downloads.
func TestEmbeddedPonytailIsThePinnedOne(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, skills.Builtin); err != nil {
		t.Fatal(err)
	}
	digest, err := contentDigest(filepath.Join(root, "builtin", PonytailSkill), []string{"LICENSE", "SKILL.md"})
	if entry := thirdPartySkills[PonytailSkill]; err != nil || digest != entry.Digest || entry.Author() != "DietrichGebert" {
		t.Fatalf("digest %s, author %s, %v", digest, entry.Author(), err)
	}
}

func TestInstallThirdPartySkill(t *testing.T) {
	for _, agent := range []string{"codex", "claude", "antigravity"} {
		t.Run(agent, func(t *testing.T) {
			origin := thirdPartyOrigin(t)
			origin.pin(t, "1.0.0", map[string]string{"SKILL.md": "one\n", "LICENSE": "MIT\n", "old.md": "old\n"})
			home := t.TempDir()
			result, err := Install(agent, Options{HomeDir: home, Skill: RepoPolishSkill})
			if err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(home, "."+agent, "skills", RepoPolishSkill)
			if agent == "antigravity" {
				want = filepath.Join(home, ".gemini", "config", "skills", RepoPolishSkill)
			}
			if result.Outcome != "installed" || result.Version != "1.0.0" || result.Destination != want {
				t.Fatalf("result = %#v", result)
			}
			if readText(t, filepath.Join(want, "SKILL.md")) != "one\n" || readText(t, filepath.Join(want, "LICENSE")) != "MIT\n" {
				t.Fatal("content was not installed")
			}
			if _, err := os.Lstat(filepath.Join(want, ".git")); !os.IsNotExist(err) {
				t.Fatalf("repository metadata was installed: %v", err)
			}
			var record auditRecord
			if err := json.Unmarshal([]byte(readText(t, result.AuditPath)), &record); err != nil {
				t.Fatal(err)
			}
			entry := thirdPartySkills[RepoPolishSkill]
			if record.Status != "succeeded" || record.Package != RepoPolishSkill || record.Origin != entry.Origin || record.Revision != entry.Revision {
				t.Fatalf("audit = %#v", record)
			}

			// The intact pinned version must not need the origin again.
			offline := func(string, string, string) error { t.Fatal("unexpected network access"); return nil }
			if again, err := Install(agent, Options{HomeDir: home, Skill: RepoPolishSkill, Fetch: offline}); err != nil || again.Outcome != "already" {
				t.Fatalf("again = %#v, %v", again, err)
			}

			writeFile(t, filepath.Join(want, "mine.txt"), "mine")
			origin.pin(t, "1.1.0", map[string]string{"SKILL.md": "two\n"}, "old.md")
			if next, err := Install(agent, Options{HomeDir: home, Skill: RepoPolishSkill}); err != nil || next.Outcome != "upgraded" {
				t.Fatalf("upgrade = %#v, %v", next, err)
			}
			if readText(t, filepath.Join(want, "SKILL.md")) != "two\n" || readText(t, filepath.Join(want, "mine.txt")) != "mine" {
				t.Fatal("upgrade did not replace managed files and keep the user's file")
			}
			if _, err := os.Lstat(filepath.Join(want, "old.md")); !os.IsNotExist(err) {
				t.Fatalf("stale managed file remains: %v", err)
			}
		})
	}
}

func TestOffersPinnedThirdPartyWorkspaceCopy(t *testing.T) {
	origin := thirdPartyOrigin(t)
	origin.pin(t, "1.0.0", map[string]string{"SKILL.md": "---\nname: repo-polish\ndescription: Review repository presentation.\n---\n", "LICENSE": "MIT\n"})
	home, root := t.TempDir(), t.TempDir()
	installed, err := Install("claude", Options{HomeDir: home, WorkspaceRoot: root, Skill: RepoPolishSkill})
	if err != nil {
		t.Fatal(err)
	}
	offers := Offers(home, root, "codex")
	if len(offers) != 1 || offers[0].Name != RepoPolishSkill || offers[0].Description != "Review repository presentation." {
		t.Fatalf("offers = %+v", offers)
	}
	if err := os.WriteFile(filepath.Join(installed.Destination, "SKILL.md"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Offers(home, root, "codex"); len(got) != 0 {
		t.Fatalf("tampered offered: %+v", got)
	}
}

func TestThirdPartyFailuresPreserveDestination(t *testing.T) {
	origin := thirdPartyOrigin(t)
	origin.pin(t, "1.0.0", map[string]string{"SKILL.md": "one\n", "LICENSE": "MIT\n"})
	home := t.TempDir()
	installed, err := Install("claude", Options{HomeDir: home, Skill: RepoPolishSkill})
	if err != nil {
		t.Fatal(err)
	}
	origin.pin(t, "1.1.0", map[string]string{"SKILL.md": "two\n"})
	content := func(files map[string]string) func(string, string, string) error {
		return func(_, _, destination string) error {
			for name, text := range files {
				writeFile(t, filepath.Join(destination, "skills", "repo-polish", name), text)
			}
			return nil
		}
	}
	for code, fetch := range map[string]func(string, string, string) error{
		"git-missing":        func(string, string, string) error { return gitexec.ErrGitMissing },
		"origin-unavailable": func(string, string, string) error { return errors.New("offline") },
		"integrity-mismatch": content(map[string]string{"SKILL.md": "tampered\n", "LICENSE": "MIT\n"}),
	} {
		for _, home := range []string{home, t.TempDir()} {
			_, err := Install("claude", Options{HomeDir: home, Skill: RepoPolishSkill, Fetch: fetch})
			var f Failure
			if !errors.As(err, &f) || f.Code != code {
				t.Fatalf("error = %#v, want %s", err, code)
			}
		}
		if readText(t, filepath.Join(installed.Destination, "SKILL.md")) != "one\n" {
			t.Fatalf("%s changed the installed skill", code)
		}
	}
	_, err = Install("claude", Options{HomeDir: home, Skill: RepoPolishSkill, Fetch: content(map[string]string{"SKILL.md": "two\n"})})
	var f Failure
	if !errors.As(err, &f) || f.Code != "integrity-mismatch" {
		t.Fatalf("incomplete content: %v", err)
	}
}

func TestThirdPartyRefusesUnmanagedDestinationBeforeNetwork(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, ".claude", "skills", RepoPolishSkill)
	writeFile(t, filepath.Join(target, "SKILL.md"), "mine")
	_, err := Install("claude", Options{HomeDir: home, Skill: RepoPolishSkill, Fetch: func(string, string, string) error {
		t.Fatal("unexpected network access")
		return nil
	}})
	var f Failure
	if !errors.As(err, &f) || f.Code != "unknown-destination" || readText(t, filepath.Join(target, "SKILL.md")) != "mine" {
		t.Fatalf("error = %v", err)
	}
}

func TestInstallPonytail(t *testing.T) {
	for _, agent := range []string{"codex", "claude", "antigravity"} {
		t.Run(agent, func(t *testing.T) {
			origin := thirdPartyOrigin(t, PonytailSkill)
			writeFile(t, filepath.Join(origin.root, "hooks", "install.sh"), "not a skill file\n")
			writeFile(t, filepath.Join(origin.root, "commands", "run.md"), "not a skill file\n")
			writeFile(t, filepath.Join(origin.root, "skills", "other", "SKILL.md"), "not a skill file\n")
			origin.pin(t, "5.4.0", map[string]string{"SKILL.md": "---\nname: ponytail\n---\ncode\n", "LICENSE": "MIT\n"})
			home := t.TempDir()
			result, err := Install(agent, Options{HomeDir: home, Skill: PonytailSkill})
			if err != nil || result.Outcome != "installed" {
				t.Fatalf("install = %#v, %v", result, err)
			}
			for file, want := range map[string]string{"SKILL.md": "---\nname: ponytail\n---\ncode\n", "LICENSE": "MIT\n"} {
				if got := readText(t, filepath.Join(result.Destination, file)); got != want {
					t.Fatalf("%s = %q", file, got)
				}
			}
			for _, file := range []string{"hooks", "commands", "other"} {
				if _, err := os.Lstat(filepath.Join(result.Destination, file)); !os.IsNotExist(err) {
					t.Fatalf("unexpected origin content %s: %v", file, err)
				}
			}
			var m marker
			if err := json.Unmarshal([]byte(readText(t, filepath.Join(result.Destination, ".cerne-install.json"))), &m); err != nil || strings.Join(m.Files, ",") != "LICENSE,SKILL.md" {
				t.Fatalf("marker = %#v, %v", m, err)
			}
			if again, err := Install(agent, Options{HomeDir: home, Skill: PonytailSkill, Fetch: func(string, string, string) error {
				t.Fatal("intact install fetched origin")
				return nil
			}}); err != nil || again.Outcome != "already" {
				t.Fatalf("again = %#v, %v", again, err)
			}
			writeFile(t, filepath.Join(result.Destination, "mine.txt"), "mine")
			origin.pin(t, "5.5.0", map[string]string{"SKILL.md": "new code\n", "LICENSE": "new MIT\n"})
			if next, err := Install(agent, Options{HomeDir: home, Skill: PonytailSkill}); err != nil || next.Outcome != "upgraded" {
				t.Fatalf("upgrade = %#v, %v", next, err)
			}
			if readText(t, filepath.Join(result.Destination, "LICENSE")) != "new MIT\n" || readText(t, filepath.Join(result.Destination, "mine.txt")) != "mine" {
				t.Fatal("upgrade lost the license or user file")
			}
		})
	}
}

func TestPonytailLicenseIntegrity(t *testing.T) {
	origin := thirdPartyOrigin(t, PonytailSkill)
	origin.pin(t, "5.4.0", map[string]string{"SKILL.md": "skill\n", "LICENSE": "MIT\n"})
	for _, test := range []struct {
		name      string
		files     map[string]string
		link      bool
		directory bool
	}{
		{"missing", map[string]string{"skills/ponytail/SKILL.md": "skill\n"}, false, false},
		{"changed", map[string]string{"skills/ponytail/SKILL.md": "skill\n", "LICENSE": "changed\n"}, false, false},
		{"conflicting", map[string]string{"skills/ponytail/SKILL.md": "skill\n", "skills/ponytail/LICENSE": "own\n", "LICENSE": "MIT\n"}, false, false},
		{"symlink", map[string]string{"skills/ponytail/SKILL.md": "skill\n", "target": "MIT\n"}, true, false},
		{"non-regular", map[string]string{"skills/ponytail/SKILL.md": "skill\n"}, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fetch := func(_, _, destination string) error {
				for name, content := range test.files {
					writeFile(t, filepath.Join(destination, name), content)
				}
				if test.link {
					if err := os.Symlink("target", filepath.Join(destination, "LICENSE")); err != nil {
						t.Skip("symbolic links are unavailable")
					}
				}
				if test.directory {
					if err := os.Mkdir(filepath.Join(destination, "LICENSE"), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				return nil
			}
			for _, agent := range []string{"codex", "claude", "antigravity"} {
				result, err := Install(agent, Options{HomeDir: t.TempDir(), Skill: PonytailSkill, Fetch: fetch})
				var failure Failure
				if !errors.As(err, &failure) || failure.Code != "integrity-mismatch" {
					t.Fatalf("%s: result = %#v, error = %v", agent, result, err)
				}
				if _, err := os.Lstat(result.Destination); !os.IsNotExist(err) {
					t.Fatalf("%s: partial destination: %v", agent, err)
				}
			}
		})
	}
}

func TestPonytailExistingCopyWithoutVersion(t *testing.T) {
	for _, agent := range []string{"codex", "claude", "antigravity"} {
		home := t.TempDir()
		path, _ := TargetPath(home, agent, PonytailSkill)
		writeFile(t, filepath.Join(path, "SKILL.md"), "---\nname: ponytail\n---\n")
		_, err := Install(agent, Options{HomeDir: home, Skill: PonytailSkill, Fetch: func(string, string, string) error {
			t.Fatal("unmanaged copy fetched origin")
			return nil
		}})
		var failure Failure
		if !errors.As(err, &failure) || failure.Code != "unknown-destination" {
			t.Fatalf("%s: %v", agent, err)
		}
	}
}

func TestPonytailUnsafeLicensePath(t *testing.T) {
	for _, path := range []string{"../LICENSE", "/tmp/LICENSE", "nested/../LICENSE"} {
		t.Run(path, func(t *testing.T) {
			previous := thirdPartySkills[PonytailSkill]
			entry := previous
			entry.LicensePath = path
			thirdPartySkills[PonytailSkill] = entry
			t.Cleanup(func() { thirdPartySkills[PonytailSkill] = previous })
			_, err := Install("codex", Options{HomeDir: t.TempDir(), Skill: PonytailSkill, Fetch: func(_, _, destination string) error {
				writeFile(t, filepath.Join(destination, "skills", "ponytail", "SKILL.md"), "skill\n")
				return nil
			}})
			var failure Failure
			if !errors.As(err, &failure) || failure.Code != "integrity-mismatch" {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

type originRepository struct {
	root, skill string
}

// thirdPartyOrigin replaces the catalog entry with a local repository for the duration of the test.
func thirdPartyOrigin(t *testing.T, names ...string) originRepository {
	t.Helper()
	skill := RepoPolishSkill
	if len(names) != 0 {
		skill = names[0]
	}
	previous := thirdPartySkills[skill]
	t.Cleanup(func() { thirdPartySkills[skill] = previous })
	origin := originRepository{root: t.TempDir(), skill: skill}
	origin.git(t, "init", "--quiet")
	return origin
}

func (o originRepository) pin(t *testing.T, version string, files map[string]string, removed ...string) {
	t.Helper()
	root := filepath.Join(o.root, "skills", o.skill)
	for name, text := range files {
		path := filepath.Join(root, name)
		if o.skill == PonytailSkill && name == "LICENSE" {
			path = filepath.Join(o.root, name)
		}
		writeFile(t, path, text)
	}
	for _, name := range removed {
		path := filepath.Join(root, name)
		if o.skill == PonytailSkill && name == "LICENSE" {
			path = filepath.Join(o.root, name)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	o.git(t, "add", "--all")
	o.git(t, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--quiet", "-m", version)
	paths, err := safeWalk(o.root, "skills/"+o.skill)
	if err != nil {
		t.Fatal(err)
	}
	if o.skill == PonytailSkill {
		license, err := os.ReadFile(filepath.Join(o.root, "LICENSE"))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(root, "LICENSE"), string(license))
		paths = append(paths, "LICENSE")
		defer os.Remove(filepath.Join(root, "LICENSE"))
	}
	digest, err := contentDigest(root, paths)
	if err != nil {
		t.Fatal(err)
	}
	entry := ThirdPartySkill{Origin: o.root, License: "MIT", Version: version,
		Revision: o.git(t, "rev-parse", "HEAD"), Path: "skills/" + o.skill, Digest: digest}
	if o.skill == PonytailSkill {
		entry.LicensePath = "LICENSE"
	}
	thirdPartySkills[o.skill] = entry
}

func (o originRepository) git(t *testing.T, args ...string) string {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-C", o.root, "-c", "core.autocrlf=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}
