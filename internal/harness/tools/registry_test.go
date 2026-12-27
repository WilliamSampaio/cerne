package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
)

func TestRegistryEditRequiresLastReadAndDetectsChanges(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "code.go")
	if err := os.WriteFile(path, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	registry := Registry{Root: root, Policy: Policy{Allow: map[string]bool{"edit_file": true}}}
	edit := []byte(`{"path":"code.go","old_text":"old","new_text":"new"}`)
	if _, err := registry.Execute("edit_file", edit); err == nil {
		t.Fatal("edit without reading succeeded")
	}
	if _, err := registry.Execute("read_file", []byte(`{"path":"code.go"}`)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("old\nchanged\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Execute("edit_file", edit); err == nil {
		t.Fatal("stale edit succeeded")
	}
	if _, err := registry.Execute("read_file", []byte(`{"path":"code.go"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Execute("edit_file", edit); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "new") {
		t.Fatalf("file=%q err=%v", data, err)
	}
	if out, err := registry.Execute("edit_file", []byte(`{"path":"created.txt","old_text":"","new_text":"created"}`)); err != nil || out != "created created.txt" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if _, err := os.Stat(filepath.Join(root, "created.txt")); err != nil {
		t.Fatal(err)
	}
	// After its own edit the agent may edit again without reading; a change by someone else still fails.
	if out, err := registry.Execute("edit_file", []byte(`{"path":"created.txt","old_text":"created","new_text":"again"}`)); err != nil || out != "edited created.txt" {
		t.Fatalf("second edit out=%q err=%v", out, err)
	}
	if err := os.WriteFile(filepath.Join(root, "created.txt"), []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Execute("edit_file", []byte(`{"path":"created.txt","old_text":"outside","new_text":"x"}`)); err == nil {
		t.Fatal("edit after an outside change succeeded")
	}
}

func TestRegistryShellUsesTurnCancellation(t *testing.T) {
	registry := Registry{Root: t.TempDir(), Policy: Policy{Allow: map[string]bool{"shell": true}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := registry.ExecuteContext(ctx, "shell", []byte(`{"command":"echo should-not-run"}`))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestExecuteApprovedRunsWithoutChangingThePolicy(t *testing.T) {
	registry := &Registry{Root: t.TempDir()}
	args := []byte(`{"path":"a.txt","old_text":"","new_text":"x"}`)
	if _, err := registry.ExecuteContext(t.Context(), "edit_file", args); err == nil {
		t.Fatal("edit ran without approval")
	}
	if out, err := registry.ExecuteApproved(t.Context(), "edit_file", args); err != nil || out != "created a.txt" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if registry.Policy.Allow != nil {
		t.Fatalf("policy changed: %v", registry.Policy.Allow)
	}
}

func TestLoadSkillReadsOnlyListedSkills(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".agents", "skills", "review")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\ndescription: d\n---\nReview body"), 0o644); err != nil {
		t.Fatal(err)
	}
	if names := (Registry{Access: "read"}).Definitions(); slices.ContainsFunc(names, func(tool conn.Tool) bool { return tool.Name == "load_skill" }) {
		t.Fatal("load_skill offered to a role without skills")
	}
	registry := &Registry{Root: root, Access: "read", Skills: []string{"review"}, SkillDirs: []string{filepath.Join(root, ".agents", "skills")}}
	if out, err := registry.ExecuteApproved(t.Context(), "load_skill", []byte(`{"name":"review"}`)); err != nil || !strings.Contains(out, "Review body") {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := registry.ExecuteApproved(t.Context(), "load_skill", []byte(`{"name":"other"}`)); err == nil {
		t.Fatal("unlisted skill loaded")
	}
}

// Models rename arguments: a missing new_text must not delete the code (spec 046, measured with Nemotron).
func TestCallWithoutARequiredArgumentChangesNothing(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "code.go")
	if err := os.WriteFile(path, []byte("old code"), 0o600); err != nil {
		t.Fatal(err)
	}
	registry := &Registry{Root: root}
	if _, err := registry.ExecuteApproved(t.Context(), "read_file", []byte(`{"path":"code.go"}`)); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{
		`{"path":"code.go","old_text":"old","new_content":"new"}`:  "missing new_text (text); it needs path, old_text, new_text and got new_content, old_text, path",
		`{"path":"code.go","old_string":"old","new_string":"new"}`: "missing old_text, new_text",
		`{"path":"code.go","old_text":"old","new_text":null}`:      "missing new_text",
		`{"path":"empty.go","old_text":"","new_content":"new"}`:    "missing new_text",
	} {
		if _, err := registry.ExecuteApproved(t.Context(), "edit_file", []byte(args)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", args, err, want)
		}
	}
	if data, _ := os.ReadFile(path); string(data) != "old code" {
		t.Errorf("file changed: %q", data)
	}
	if _, err := os.Stat(filepath.Join(root, "empty.go")); !os.IsNotExist(err) {
		t.Errorf("empty file created: %v", err)
	}
	if _, err := registry.ExecuteApproved(t.Context(), "edit_file", []byte(`{"path":"code.go","old_text":"old ","new_text":""}`)); err != nil {
		t.Errorf("an explicit empty new_text still deletes: %v", err)
	}
}

func TestEditFileCreatesTheFolderOfANewFile(t *testing.T) {
	root := t.TempDir()
	registry := &Registry{Root: root}
	if _, err := registry.ExecuteApproved(t.Context(), "edit_file", []byte(`{"path":"a/b/new.go","old_text":"","new_text":"package b"}`)); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "a", "b", "new.go")); string(data) != "package b" {
		t.Errorf("content: %q", data)
	}
	if _, err := registry.ExecuteApproved(t.Context(), "edit_file", []byte(`{"path":"../out/new.go","old_text":"","new_text":"x"}`)); err == nil {
		t.Error("created a file outside the workspace")
	}
}
