package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

func TestAgentLoadsWorkspaceContextWithoutDocumentContents(t *testing.T) {
	home, root := t.TempDir(), filepath.Join(t.TempDir(), "example")
	for _, dir := range []string{"knowledge/product", "knowledge/specs", "knowledge/decisions", "knowledge/policies", "knowledge/runs", "app"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"), []byte(`{"name":"example","version":3,"repositories":[{"name":"app"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "knowledge", "product", "secret.txt"), []byte("PRIVATE_DOCUMENT_SENTINEL"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := openai.NewStore(home)
	if err := store.Save(openai.Credential{ClientID: "test-client", Subject: "test-subject", AccessToken: "fake-token"}); err != nil {
		t.Fatal(err)
	}
	oldContext, oldConnection, oldCWD := agentContext, agentConnection, mustCWD
	defer func() { agentContext, agentConnection, mustCWD = oldContext, oldConnection, oldCWD }()
	agentContext = func(ctx context.Context, cwd, repo string) (wsctx.Result, error) {
		return wsctx.LoadExecutable(ctx, cliBinary, cwd, repo)
	}
	mustCWD = func() string { return root }
	model := fake.New(nil, []fake.Step{{Check: func(request conn.Request) error {
		if !strings.Contains(request.Instructions, "example") || !strings.Contains(request.Instructions, filepath.Join(root, "knowledge")) || strings.Contains(request.Instructions, "PRIVATE_DOCUMENT_SENTINEL") {
			t.Errorf("instructions=%q", request.Instructions)
		}
		return nil
	}, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}}})
	agentConnection = func(string) conn.Connection { return model }
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "hello", "--model", "fake-model"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	sessions, err := session.List(filepath.Join(store.Root, "sessions"))
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions=%#v err=%v", sessions, err)
	}
	if sessions[0].CWD != filepath.Join(root, "app") {
		t.Fatalf("cwd=%q", sessions[0].CWD)
	}
	log, err := os.ReadFile(filepath.Join(store.Root, "sessions", sessions[0].ID+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(log, []byte(`"context_loaded"`)) || !bytes.Contains(log, []byte(`"mode":"workspace"`)) || bytes.Contains(log, []byte("PRIVATE_DOCUMENT_SENTINEL")) {
		t.Fatalf("log=%s", log)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runAgent([]string{"--prompt", "hello", "--model", "fake-model", "--repo", "unknown"}, &stdout, &stderr, localizer{}, home); code != 3 || !strings.Contains(stderr.String(), "agent-repo-unknown") {
		t.Fatalf("unknown repo code=%d stderr=%s", code, stderr.String())
	}
}

func TestAgentOutsideWorkspaceUsesGenericMode(t *testing.T) {
	home, cwd := t.TempDir(), t.TempDir()
	store := openai.NewStore(home)
	if err := store.Save(openai.Credential{ClientID: "test-client", Subject: "test-subject", AccessToken: "fake-token"}); err != nil {
		t.Fatal(err)
	}
	oldContext, oldConnection, oldCWD := agentContext, agentConnection, mustCWD
	defer func() { agentContext, agentConnection, mustCWD = oldContext, oldConnection, oldCWD }()
	agentContext = func(ctx context.Context, cwd, repo string) (wsctx.Result, error) {
		return wsctx.LoadExecutable(ctx, cliBinary, cwd, repo)
	}
	mustCWD = func() string { return cwd }
	agentConnection = func(string) conn.Connection {
		return fake.New(nil, []fake.Step{{Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}}})
	}
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "hello", "--model", "fake-model"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	sessions, err := session.List(filepath.Join(store.Root, "sessions"))
	if err != nil || len(sessions) != 1 || sessions[0].CWD != cwd {
		t.Fatalf("sessions=%#v err=%v", sessions, err)
	}
	log, err := os.ReadFile(filepath.Join(store.Root, "sessions", sessions[0].ID+".jsonl"))
	if err != nil || !bytes.Contains(log, []byte(`"mode":"generic"`)) {
		t.Fatalf("log=%s err=%v", log, err)
	}
}
