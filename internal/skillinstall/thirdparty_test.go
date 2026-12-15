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
)

func TestThirdPartyCatalogIsPinned(t *testing.T) {
	for name, entry := range thirdPartySkills {
		if !strings.HasPrefix(entry.Origin, "https://") || entry.License == "" || !validSemver(entry.Version) || unsafeRelative(entry.Path) || strings.Contains(entry.Version, "-") ||
			!regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(entry.Revision) || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(entry.Digest) {
			t.Fatalf("%s is not fully pinned: %#v", name, entry)
		}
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

type originRepository string

// thirdPartyOrigin replaces the catalog entry with a local repository for the duration of the test.
func thirdPartyOrigin(t *testing.T) originRepository {
	t.Helper()
	previous := thirdPartySkills[RepoPolishSkill]
	t.Cleanup(func() { thirdPartySkills[RepoPolishSkill] = previous })
	origin := originRepository(t.TempDir())
	origin.git(t, "init", "--quiet")
	return origin
}

func (o originRepository) pin(t *testing.T, version string, files map[string]string, removed ...string) {
	t.Helper()
	root := filepath.Join(string(o), "skills", "repo-polish")
	for name, text := range files {
		writeFile(t, filepath.Join(root, name), text)
	}
	for _, name := range removed {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	o.git(t, "add", "--all")
	o.git(t, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--quiet", "-m", version)
	paths, err := safeWalk(string(o), "skills/repo-polish")
	if err != nil {
		t.Fatal(err)
	}
	digest, err := contentDigest(root, paths)
	if err != nil {
		t.Fatal(err)
	}
	thirdPartySkills[RepoPolishSkill] = ThirdPartySkill{Origin: string(o), License: "MIT", Version: version,
		Revision: o.git(t, "rev-parse", "HEAD"), Path: "skills/repo-polish", Digest: digest}
}

func (o originRepository) git(t *testing.T, args ...string) string {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-C", string(o), "-c", "core.autocrlf=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}
