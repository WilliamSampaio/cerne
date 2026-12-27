package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePathConfinesWorkspaceAndSymlinks(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "src")
	if err := os.Mkdir(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(root, "src/new.go"); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip("symlink unavailable")
	}
	if got, err := Resolve(root, filepath.Join(inside, "new.go")); err != nil || got != filepath.Join(inside, "new.go") {
		t.Fatalf("absolute path inside: %q %v", got, err)
	}
	if got, err := ResolveRead(inside, root, filepath.Join(root, "README.md")); err != nil || got != filepath.Join(root, "README.md") {
		t.Fatalf("absolute path inside the reading root: %q %v", got, err)
	}
	if _, err := ResolveRead(inside, root, filepath.Join(outside, "x")); err == nil {
		t.Fatal("read outside the reading root")
	}
	for _, name := range []string{"/etc/passwd", "../outside", "link/file", root + "-sibling/x", root + "/../x", filepath.Join(root, "link", "file")} {
		if _, err := Resolve(root, name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}
