package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadListSearchAndEdit(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	value, err := ReadFile(root, "a.txt", 1, 1)
	if err != nil || value != "two\n" {
		t.Fatalf("%q %v", value, err)
	}
	files, err := ListFiles(root, "**/*.txt")
	if err != nil || len(files) != 1 {
		t.Fatalf("%v %v", files, err)
	}
	matches, err := Search(root, "two", "*.txt")
	if err != nil || len(matches) != 1 {
		t.Fatalf("%v %v", matches, err)
	}
	hash := FileHash([]byte("one\ntwo\nthree\n"))
	if err := EditFile(root, "a.txt", "two", "TWO", hash); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "TWO") {
		t.Fatal(string(data))
	}
	if err := EditFile(root, "a.txt", "missing", "x", FileHash(data)); err == nil {
		t.Fatal("missing edit accepted")
	}
}
