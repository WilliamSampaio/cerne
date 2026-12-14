package gitexec

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteReaderReadsLiteralLocalOrigin(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git não está disponível")
	}
	read, err := FindRemoteReader()
	if err != nil {
		t.Fatal(err)
	}
	repository := t.TempDir()
	git := func(directory string, args ...string) {
		t.Helper()
		command := exec.Command("git", append([]string{"-C", directory}, args...)...)
		command.Env = cleanEnvironment(os.Environ())
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, output)
		}
	}
	git(repository, "init", "--quiet")
	if _, err := read(repository); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatalf("sem remoto = %v", err)
	}

	included := filepath.Join(t.TempDir(), "included")
	if err := os.WriteFile(included, []byte("[remote \"origin\"]\n\turl = https://included.invalid/x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(repository, "config", "include.path", filepath.ToSlash(included))
	if _, err := read(repository); !errors.Is(err, ErrRemoteNotFound) {
		t.Fatalf("include deveria ser ignorado: %v", err)
	}

	origin := "https://example.invalid/org/repo.git"
	git(repository, "config", "remote.origin.url", origin)
	git(repository, "config", "url.https://user:secret@example.invalid/.insteadOf", "https://example.invalid/")
	if got, err := read(repository); err != nil || got != origin {
		t.Fatalf("origem = %q, %v", got, err)
	}

	git(repository, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "--quiet", "--allow-empty", "-m", "x")
	worktree := filepath.Join(t.TempDir(), "worktree")
	git(repository, "worktree", "add", "--quiet", "--detach", worktree)
	if got, err := read(worktree); err != nil || got != origin {
		t.Fatalf("worktree = %q, %v", got, err)
	}

	git(repository, "config", "--add", "remote.origin.url", "https://secret.invalid/y")
	if _, err := read(repository); !errors.Is(err, ErrRemoteAmbiguous) || strings.Contains(err.Error(), "secret") {
		t.Fatalf("múltiplo = %v", err)
	}
	if _, err := read(t.TempDir()); err == nil || errors.Is(err, ErrRemoteAmbiguous) {
		t.Fatalf("fora de repositório = %v", err)
	}
}
