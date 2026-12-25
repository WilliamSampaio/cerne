package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
