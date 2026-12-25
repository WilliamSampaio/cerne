package main

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tools"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	if code := runAgent([]string{"--resume", log.ID, "--repo", "other", "--prompt", "hi"}, &stdout, &stderr, localizer{}, home); code != 2 {
		t.Fatalf("repo conflict code=%d", code)
	}
	for i := 0; i < 2; i++ {
		more, err := session.Create(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := more.Append("session_started", 0, map[string]any{"cwd": t.TempDir(), "model": "test"}); err != nil {
			t.Fatal(err)
		}
		if err := more.Close(); err != nil {
			t.Fatal(err)
		}
	}
	stdout.Reset()
	stderr.Reset()
	if code := runAgent([]string{"sessions", "--json", "--limit", "1"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("page code=%d", code)
	}
	var first struct {
		Sessions   []session.Summary `json:"sessions"`
		NextCursor string            `json:"next_cursor"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &first); err != nil || len(first.Sessions) != 1 || first.NextCursor == "" {
		t.Fatalf("first page=%s err=%v", stdout.String(), err)
	}
	stdout.Reset()
	if code := runAgent([]string{"sessions", "--json", "--limit", "1", "--cursor", first.NextCursor}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("second page code=%d", code)
	}
	var second struct {
		Sessions []session.Summary `json:"sessions"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &second); err != nil || len(second.Sessions) != 1 || second.Sessions[0].ID == first.Sessions[0].ID {
		t.Fatalf("second page=%s err=%v", stdout.String(), err)
	}
}

func TestAgentResumeKilledShellHelper(t *testing.T) {
	if os.Getenv("CERNE_RESUME_CHILD") != "1" {
		return
	}
	dir := os.Getenv("CERNE_RESUME_DIR")
	log, err := session.Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct {
		kind string
		data any
	}{
		{"session_started", map[string]any{"cwd": dir, "model": "fake", "instructions": "fixed"}},
		{"user_message", map[string]any{"text": "run shell"}},
		{"model_response", map[string]any{"status": "completed", "items": []any{map[string]any{"type": "tool_call", "call_id": "shell-1", "name": "shell"}}}},
		{"approval", map[string]any{"call_id": "shell-1", "decision": "approved", "source": "user"}},
		{"tool_call_started", map[string]any{"call_id": "shell-1", "name": "shell"}},
	} {
		if err := log.Append(entry.kind, 1, entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "ready"), []byte(log.ID), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _ = tools.RunShell(context.Background(), dir, "sleep 2", 3*time.Second)
}

func TestAgentResumeAfterKilledShell(t *testing.T) {
	if os.Getenv("CERNE_RESUME_CHILD") != "" {
		return
	}
	dir := t.TempDir()
	child := exec.Command(os.Args[0], "-test.run=^TestAgentResumeKilledShellHelper$")
	child.Env = append(os.Environ(), "CERNE_RESUME_CHILD=1", "CERNE_RESUME_DIR="+dir)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer child.Process.Kill()
	ready := filepath.Join(dir, "ready")
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	id, err := os.ReadFile(ready)
	if err != nil {
		t.Fatal(err)
	}
	_ = child.Process.Kill()
	_ = child.Wait()
	log, projection, err := session.Resume(filepath.Join(dir, string(id)+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if len(projection.Items) == 0 || projection.Items[len(projection.Items)-1].Output != "interrupted" {
		t.Fatalf("resume items=%#v", projection.Items)
	}
}

func TestAgentResumeContinuesSavedConversation(t *testing.T) {
	home := t.TempDir()
	store := openai.NewStore(home)
	if err := store.Save(openai.Credential{ClientID: "test-client", Subject: "test-subject", AccessToken: "fake-token"}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(store.Root, "sessions")
	log, err := session.Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	log.Append("session_started", 0, map[string]any{"cwd": t.TempDir(), "model": "fake-model", "instructions": "saved instructions", "tools": []any{}})
	log.Append("user_message", 1, map[string]any{"text": "old message"})
	id := log.ID
	log.Close()
	model := fake.New(nil, []fake.Step{{Check: func(request conn.Request) error {
		if request.Model != "fake-model" || request.Instructions != "saved instructions" || len(request.Items) != 2 || request.Items[0].Text != "old message" {
			t.Errorf("request=%#v", request)
		}
		return nil
	}, Events: []conn.Event{{Type: conn.TextDelta, Text: "continued"}, {Type: conn.Final, Status: conn.Completed}}}})
	old := agentConnection
	agentConnection = func(string) conn.Connection { return model }
	defer func() { agentConnection = old }()
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--resume", id, "--prompt", "new message"}, &stdout, &stderr, localizer{}, home); code != 0 || !bytes.Contains(stdout.Bytes(), []byte("continued")) {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestAgentInteractiveKeepsOneConversation(t *testing.T) {
	home := t.TempDir()
	store := openai.NewStore(home)
	if err := store.Save(openai.Credential{ClientID: "test-client", Subject: "test-subject", AccessToken: "fake-token"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Root, "default-model"), []byte("fake-model"), 0o600); err != nil {
		t.Fatal(err)
	}
	model := fake.New(nil, []fake.Step{
		{Events: []conn.Event{{Type: conn.TextDelta, Text: "one"}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: func(r conn.Request) error {
			if len(r.Items) != 3 || r.Items[0].Text != "first" || r.Items[1].Text != "one" || r.Items[2].Text != "second" {
				t.Errorf("history=%#v", r.Items)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.TextDelta, Text: "two"}, {Type: conn.Final, Status: conn.Completed}}},
	})
	oldConnection, oldInput, oldTerminal := agentConnection, setupInput, setupInputIsTerminal
	defer func() { agentConnection, setupInput, setupInputIsTerminal = oldConnection, oldInput, oldTerminal }()
	agentConnection = func(string) conn.Connection { return model }
	setupInput = func() io.Reader { return strings.NewReader("first\nsecond\n/exit\n") }
	setupInputIsTerminal = func() bool { return true }
	var stdout, stderr bytes.Buffer
	if code := runAgent(nil, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	sessions, err := session.List(filepath.Join(store.Root, "sessions"))
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions=%#v err=%v", sessions, err)
	}
}
