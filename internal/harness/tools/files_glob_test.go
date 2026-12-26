package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func TestSearchSkipsSymbolicLinksOutsideRoot(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.json"), []byte("refresh_token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(outside, "secret.json"), filepath.Join(root, "notes")); err != nil {
		t.Skip("symbolic links unavailable:", err)
	}
	matches, err := Search(root, "refresh", "")
	if err != nil || len(matches) != 0 {
		t.Fatalf("matches=%#v err=%v", matches, err)
	}
	files, err := ListFiles(root, "")
	if err != nil || len(files) != 0 {
		t.Fatalf("files=%#v err=%v", files, err)
	}
}

func TestListFilesTruncatesLargeTreesWithNotice(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < maxListedFiles+5; i++ {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("f%04d.txt", i)), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	registry := &Registry{Root: root}
	out, err := registry.Execute("list_files", []byte(`{"glob":"*.txt"}`))
	if err != nil || !strings.Contains(out, "[truncated: showing 1000 of 1005 files") {
		t.Fatalf("err=%v tail=%q", err, out[max(0, len(out)-120):])
	}
	matches, err := Search(root, "x", "")
	if err != nil || len(matches) != 200 {
		t.Fatalf("search matches=%d err=%v", len(matches), err)
	}
}

func TestListFilesGlobs(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.go", "cmd/b.go", "cmd/x/c.go", "docs/d.md"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cases := map[string]string{
		"*.go":          "a.go,cmd/b.go,cmd/x/c.go",
		"**/*.go":       "a.go,cmd/b.go,cmd/x/c.go",
		"cmd/*.go":      "cmd/b.go",
		"cmd/**/*.go":   "cmd/b.go,cmd/x/c.go",
		"cmd/**":        "cmd/b.go,cmd/x/c.go",
		"docs/*.go":     "",
		"nothing-*.txt": "",
	}
	for glob, want := range cases {
		files, err := ListFiles(root, glob)
		if err != nil || files == nil || strings.Join(files, ",") != filepath.FromSlash(want) && strings.Join(files, ",") != want {
			t.Errorf("%s: %v %v, want %s", glob, files, err, want)
		}
	}
	for _, glob := range []string{"../knowledge/**", "/etc/*", "cmd/../../x"} {
		if _, err := ListFiles(root, glob); err == nil || !strings.Contains(err.Error(), "outside the working directory") {
			t.Errorf("%s: %v", glob, err)
		}
	}
	if text, _ := (&Registry{Root: root}).Execute("list_files", []byte(`{"glob":"none*"}`)); text != "[]" {
		t.Errorf("empty listing is %q", text)
	}
}

func TestReadToolsReachTheWorkspaceButEditsStayInTheRepository(t *testing.T) {
	workspace := t.TempDir()
	repo := filepath.Join(workspace, "repo")
	for name, text := range map[string]string{"repo/a.go": "package a\n", "knowledge/specs/s.md": "decision: keep JSONL\n"} {
		path := filepath.Join(workspace, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &Registry{Root: repo, ReadRoot: workspace}
	if text, err := r.Execute("read_file", []byte(`{"path":"../knowledge/specs/s.md"}`)); err != nil || !strings.Contains(text, "keep JSONL") {
		t.Fatalf("read: %q %v", text, err)
	}
	if text, err := r.Execute("list_files", []byte(`{"glob":"../knowledge/**/*.md"}`)); err != nil || text != fmt.Sprintf("[%q]", filepath.Join("..", "knowledge", "specs", "s.md")) {
		t.Fatalf("list: %q %v", text, err)
	}
	if text, err := r.Execute("search", []byte(`{"query":"JSONL","glob":"../knowledge/**"}`)); err != nil || !strings.Contains(text, "keep JSONL") {
		t.Fatalf("search: %q %v", text, err)
	}
	rel, _ := filepath.Rel(repo, filepath.Join(outside, "secret"))
	if _, err := r.Execute("read_file", []byte(fmt.Sprintf(`{"path":%q}`, filepath.ToSlash(rel)))); err == nil {
		t.Fatal("read outside the workspace")
	}
	if _, err := r.Execute("list_files", []byte(`{"glob":"../../**"}`)); err == nil {
		t.Fatal("listed outside the workspace")
	}
	if _, err := r.Execute("edit_file", []byte(`{"path":"../knowledge/specs/s.md","old_text":"keep","new_text":"drop"}`)); err == nil {
		t.Fatal("edited outside the repository")
	}
}
