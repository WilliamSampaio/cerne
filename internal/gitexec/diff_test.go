package gitexec

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func diffRepository(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	snapshotGit(t, directory, "init", "-q", "-b", "main")
	snapshotWrite(t, filepath.Join(directory, "a.txt"), "old\n")
	snapshotWrite(t, filepath.Join(directory, ".gitignore"), "secret.env\n")
	snapshotGit(t, directory, "add", ".")
	snapshotGit(t, directory, "commit", "-qm", "first")
	return directory
}

func TestDiffReaderShowsChangesAndNewFilesWithoutTouchingTheIndex(t *testing.T) {
	read, err := FindDiffReader()
	if err != nil {
		t.Skip("Git não está disponível")
	}
	directory := diffRepository(t)
	snapshotWrite(t, filepath.Join(directory, "a.txt"), "new\n")
	snapshotWrite(t, filepath.Join(directory, "dir", "b c.txt"), "added\n")
	snapshotWrite(t, filepath.Join(directory, "bin.dat"), "\x00\x01\x02")
	snapshotWrite(t, filepath.Join(directory, "secret.env"), "TOKEN=x\n")
	if runtime.GOOS != "windows" {
		snapshotWrite(t, filepath.Join(directory, "line\nbreak.txt"), "odd\n")
	}
	// Um repositório aninhado aparece como pasta e falha no --no-index; só ele deve faltar.
	nested := filepath.Join(directory, "nested")
	snapshotGit(t, directory, "init", "-q", nested)
	snapshotWrite(t, filepath.Join(nested, "x.txt"), "inner\n")
	index, err := os.ReadFile(filepath.Join(directory, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}

	diff, complete, err := read(context.Background(), directory, 1<<20)
	if err != nil || !complete {
		t.Fatalf("complete %t, %v", complete, err)
	}
	want := []string{"-old", "+new", "b c.txt", "+added", "bin.dat"}
	if runtime.GOOS != "windows" {
		want = append(want, "+odd")
	}
	for _, expected := range want {
		if !strings.Contains(diff, expected) {
			t.Errorf("diff lacks %q:\n%s", expected, diff)
		}
	}
	if strings.Contains(diff, "TOKEN") || strings.Contains(diff, "inner") {
		t.Errorf("diff includes an ignored file or a nested repository:\n%s", diff)
	}
	after, err := os.ReadFile(filepath.Join(directory, ".git", "index"))
	if err != nil || !bytes.Equal(index, after) {
		t.Errorf("the index changed")
	}
}

func TestDiffReaderStopsAtTheLimit(t *testing.T) {
	read, err := FindDiffReader()
	if err != nil {
		t.Skip("Git não está disponível")
	}
	tracked := diffRepository(t)
	snapshotWrite(t, filepath.Join(tracked, "a.txt"), strings.Repeat("line\n", 100))
	if diff, complete, err := read(context.Background(), tracked, 200); err != nil || complete || diff != "" {
		t.Fatalf("tracked: %q, %t, %v", diff, complete, err)
	}
	untracked := diffRepository(t)
	snapshotWrite(t, filepath.Join(untracked, "big.txt"), strings.Repeat("line\n", 100))
	if diff, complete, err := read(context.Background(), untracked, 200); err != nil || complete || diff != "" {
		t.Fatalf("untracked: %q, %t, %v", diff, complete, err)
	}
	many := diffRepository(t)
	for index := range maxUntracked + 1 {
		snapshotWrite(t, filepath.Join(many, fmt.Sprintf("f%03d.txt", index)), "x\n")
	}
	if _, complete, err := read(context.Background(), many, 1<<20); err != nil || complete {
		t.Fatalf("many: %t, %v", complete, err)
	}
}

func TestDiffReaderFailsWithoutACommit(t *testing.T) {
	read, err := FindDiffReader()
	if err != nil {
		t.Skip("Git não está disponível")
	}
	directory := t.TempDir()
	snapshotGit(t, directory, "init", "-q", "-b", "main")
	snapshotWrite(t, filepath.Join(directory, "a.txt"), "x\n")
	if _, _, err := read(context.Background(), directory, 1<<20); err == nil {
		t.Fatal("a repository without HEAD has no diff to compare")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := read(ctx, diffRepository(t), 1<<20); err == nil {
		t.Fatal("a cancelled read must fail")
	}
}
