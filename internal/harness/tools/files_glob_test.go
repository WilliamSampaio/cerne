package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSearchWithEmptyGlobSearchesAllFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("needle\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	matches, err := Search(root, "needle", "")
	if err != nil || len(matches) != 1 || matches[0].Path != "a.go" {
		t.Fatalf("matches=%#v err=%v", matches, err)
	}
}
