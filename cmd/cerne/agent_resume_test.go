package main

import (
	"bytes"
	"encoding/json"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"os"
	"path/filepath"
	"testing"
)

func TestAgentSessionsJSONAndMissingResume(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".cerne", "agent", "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := session.Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	log.Append("session_started", 0, map[string]any{"cwd": t.TempDir(), "model": "test"})
	log.Append("user_message", 1, map[string]any{"text": "hello"})
	log.Close()
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"sessions", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	var result struct {
		Sessions []session.Summary `json:"sessions"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || len(result.Sessions) != 1 {
		t.Fatalf("%s %v", stdout.String(), err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runAgent([]string{"--resume", "missing", "--prompt", "hi"}, &stdout, &stderr, localizer{}, home); code != 3 {
		t.Fatalf("missing code=%d", code)
	}
	if code := runAgent([]string{"--resume", log.ID, "--model", "other", "--prompt", "hi"}, &stdout, &stderr, localizer{}, home); code != 2 {
		t.Fatalf("conflict code=%d", code)
	}
}
