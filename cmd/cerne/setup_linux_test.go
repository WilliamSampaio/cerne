package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func setupPTY(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	master := os.NewFile(uintptr(fd), "ptmx")
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		master.Close()
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		master.Close()
		t.Fatal(err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR, 0)
	if err != nil {
		master.Close()
		t.Fatal(err)
	}
	return master, slave
}

func TestSetupPTYRefusalPreservesFiles(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "app")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("git", "-C", repo, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, output)
	}
	home := filepath.Join(base, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	before := snapshotTree(t, base)
	master, slave := setupPTY(t)
	defer master.Close()
	defer slave.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, cliBinary, "setup", "--plain")
	command.Dir = repo
	command.Env = append(os.Environ(), "HOME="+home, "TERM=dumb", "NO_COLOR=1", "PATH="+filepath.Dir(cliBinary)+string(os.PathListSeparator)+os.Getenv("PATH"))
	command.Stdin, command.Stdout, command.Stderr = slave, slave, slave
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	output := make(chan string, 1)
	go func() { data, _ := io.ReadAll(master); output <- string(data) }()
	if _, err := master.Write([]byte("\n\n4\n\n\n")); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("setup: %v", err)
	}
	_ = slave.Close()
	text := <-output
	if !strings.Contains(text, "Nothing changed") || !strings.Contains(text, "cerne init") {
		t.Fatalf("output = %q", text)
	}
	if after := snapshotTree(t, base); !reflect.DeepEqual(before, after) {
		t.Fatal("PTY refusal changed files")
	}
}

func TestSetupPTYCreatesWorkspace(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "app")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("git", "-C", repo, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, output)
	}
	home := filepath.Join(base, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	before := snapshotTree(t, repo)
	master, slave := setupPTY(t)
	defer master.Close()
	defer slave.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, cliBinary, "setup", "--plain")
	command.Dir = repo
	command.Env = append(os.Environ(), "HOME="+home, "TERM=dumb", "NO_COLOR=1", "PATH="+filepath.Dir(cliBinary)+string(os.PathListSeparator)+os.Getenv("PATH"))
	command.Stdin, command.Stdout, command.Stderr = slave, slave, slave
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	output := make(chan string, 1)
	go func() { data, _ := io.ReadAll(master); output <- string(data) }()
	if _, err := master.Write([]byte("\n\n4\n\ny\n")); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("setup: %v", err)
	}
	_ = slave.Close()
	text := <-output
	if !strings.Contains(text, "✓ Create the workspace") {
		t.Fatalf("output = %q", text)
	}
	if _, err := os.Stat(filepath.Join(base, "app-workspace", "knowledge", "cerne.json")); err != nil {
		t.Fatal(err)
	}
	if after := snapshotTree(t, repo); !reflect.DeepEqual(before, after) {
		t.Fatal("source repository changed")
	}
}

func TestSetupPTYPreparesCodexWithoutNetwork(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "app")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git unavailable")
	}
	if output, err := exec.Command(git, "-C", repo, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, output)
	}
	home := filepath.Join(base, "home")
	for _, skill := range []string{"repo-polish", "ponytail"} {
		path := filepath.Join(home, ".codex", "skills", skill)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		content := "---\nname: " + skill + "\nmetadata:\n  version: 99.0.0\n---\n"
		if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tools := filepath.Join(base, "tools")
	if err := os.Mkdir(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"cerne": cliBinary, "codex": fakeAgentBinary} {
		if err := os.Symlink(target, filepath.Join(tools, name)); err != nil {
			t.Fatal(err)
		}
	}
	gitProxy := "#!/bin/sh\nfor arg do\n  if [ \"$arg\" = clone ]; then printf x > \"$CERNE_TEST_CLONE_MARKER\"; exit 97; fi\ndone\nexec \"$CERNE_TEST_REAL_GIT\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(tools, "git"), []byte(gitProxy), 0o755); err != nil {
		t.Fatal(err)
	}
	cloneMarker := filepath.Join(base, "clone-attempted")
	before := snapshotTree(t, repo)
	master, slave := setupPTY(t)
	defer master.Close()
	defer slave.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, cliBinary, "setup", "--plain")
	command.Dir = repo
	command.Env = append(os.Environ(), "HOME="+home, "CERNE_LANG=en", "TERM=dumb", "NO_COLOR=1", "PATH="+tools, "CERNE_TEST_REAL_GIT="+git, "CERNE_TEST_CLONE_MARKER="+cloneMarker)
	command.Stdin, command.Stdout, command.Stderr = slave, slave, slave
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	output := make(chan string, 1)
	go func() { data, _ := io.ReadAll(master); output <- string(data) }()
	if _, err := master.Write([]byte("\n\n\n\ny\n")); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("setup: %v", err)
	}
	_ = slave.Close()
	text := <-output
	for _, want := range []string{"✓ Create the workspace", "✓ Connect Codex", "✓ Install the skills for Codex", "approve the Cerne hook in /hooks"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, text)
		}
	}
	root := filepath.Join(base, "app-workspace")
	for _, path := range []string{filepath.Join(root, "knowledge", "cerne.json"), filepath.Join(root, ".agents", "skills", "cerne-context", "SKILL.md"), filepath.Join(home, ".codex", "hooks.json")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing %s: %v", path, err)
		}
	}
	if after := snapshotTree(t, repo); !reflect.DeepEqual(before, after) {
		t.Fatal("source repository changed")
	}
	if _, err := os.Stat(cloneMarker); !os.IsNotExist(err) {
		t.Fatalf("network clone attempted: %v", err)
	}
}
