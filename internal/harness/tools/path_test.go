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
	for _, name := range []string{"/etc/passwd", "../outside", "link/file"} {
		if _, err := Resolve(root, name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}
