package gitexec

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFetchRevisionGetsOnlyThePinnedCommit(t *testing.T) {
	origin := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		output, err := exec.Command("git", append([]string{"-C", origin, "-c", "core.autocrlf=false", "-c", "user.name=Test",
			"-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	commit := func(text string) string {
		if err := os.WriteFile(filepath.Join(origin, "file"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		run("add", "file")
		run("commit", "--quiet", "-m", "test")
		return run("rev-parse", "HEAD")
	}
	run("init", "--quiet")
	pinned := commit("pinned\n")
	commit("newer\n")

	// Hostile user configuration must not affect the download.
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[core]\n\tautocrlf = true\n[protocol]\n\tallow = never\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	destination := filepath.Join(t.TempDir(), "checkout")
	if err := FetchRevision(origin, pinned, destination); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(destination, "file")); err != nil || string(data) != "pinned\n" {
		t.Fatalf("content = %q, %v", data, err)
	}
	if err := FetchRevision(origin, strings.Repeat("0", 40), filepath.Join(t.TempDir(), "checkout")); err == nil {
		t.Fatal("unknown revision was accepted")
	}
}

func TestFetchRevisionReportsMissingGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := FetchRevision("origin", "revision", filepath.Join(t.TempDir(), "checkout")); !errors.Is(err, ErrGitMissing) {
		t.Fatalf("error = %v", err)
	}
}
