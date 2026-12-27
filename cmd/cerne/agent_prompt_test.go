package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tools"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

func promptTestSetup(t *testing.T, steps []fake.Step) string {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"NVIDIA_API_KEY", "ANTHROPIC_API_KEY", "CERNE_MEU_API_KEY"} {
		t.Setenv(name, "") // a key in the developer's environment must not reach a real provider
	}
	store := openai.NewStore(home)
	if err := store.Save(openai.Credential{ClientID: "test-client", Subject: "test-subject", AccessToken: "fake-token"}); err != nil {
		t.Fatal(err)
	}
	oldConnection, oldContext := agentConnection, agentContext
	t.Cleanup(func() { agentConnection, agentContext = oldConnection, oldContext })
	model := fake.New(nil, steps)
	agentConnection = func(string) conn.Connection { return model }
	agentContext = func(_ context.Context, cwd, repo string) (wsctx.Result, error) {
		return wsctx.Result{Mode: "generic", CWD: cwd}, nil
	}
	return home
}

func TestAgentPromptJSONRefusesShellWithoutAllow(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "call-1", Name: "shell", Arguments: json.RawMessage(`{"command":"echo SHOULD_NOT_RUN"}`)}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 12, OutputTokens: 3}}}},
		{Check: func(request conn.Request) error {
			last := request.Items[len(request.Items)-1]
			if last.Type != conn.ToolResult || !last.IsError || last.Output != "refused" {
				t.Errorf("last item=%#v", last)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.TextDelta, Text: "done"}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 15, OutputTokens: 4}}}},
	})
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "do it", "--model", "fake-model", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	var result struct {
		SchemaVersion int    `json:"schema_version"`
		Status        string `json:"status"`
		SessionID     string `json:"session_id"`
		FinalText     string `json:"final_text"`
		Steps         int    `json:"steps"`
		ToolCalls     struct {
			Total   int `json:"total"`
			Refused int `json:"refused"`
		} `json:"tool_calls"`
		Usage conn.Usage `json:"usage"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || result.SchemaVersion != 1 || result.Status != "completed" || result.SessionID == "" || result.FinalText != "done" || result.Steps != 2 || result.ToolCalls.Total != 1 || result.ToolCalls.Refused != 1 || result.Usage.InputTokens != 27 {
		t.Fatalf("result=%s err=%v", stdout.String(), err)
	}
	if _, err := os.Stat(filepath.Join(home, ".cerne", "agent", "sessions", result.SessionID+".jsonl")); err != nil {
		t.Fatal(err)
	}
}

func TestAgentPromptAllowShell(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "call-1", Name: "shell", Arguments: json.RawMessage(`{"command":"echo approved"}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: func(request conn.Request) error {
			last := request.Items[len(request.Items)-1]
			if last.IsError || !strings.Contains(last.Output, "approved") {
				t.Errorf("result=%#v", last)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "do it", "--model", "fake-model", "--role", "assistant", "--allow", "shell", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte(`"total":1`)) || !bytes.Contains(stdout.Bytes(), []byte(`"refused":0`)) {
		t.Fatalf("stdout=%s", stdout.String())
	}
}

func TestAgentPromptAllowEdit(t *testing.T) {
	root := t.TempDir()
	oldCWD := mustCWD
	mustCWD = func() string { return root }
	defer func() { mustCWD = oldCWD }()
	arguments, err := json.Marshal(map[string]string{"path": "created.txt", "old_text": "", "new_text": "created", "hash": tools.FileHash(nil)})
	if err != nil {
		t.Fatal(err)
	}
	home := promptTestSetup(t, []fake.Step{
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "edit-1", Name: "edit_file", Arguments: arguments}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: func(r conn.Request) error {
			if r.Items[len(r.Items)-1].IsError {
				t.Errorf("edit failed: %#v", r.Items)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "create", "--model", "fake-model", "--role", "assistant", "--allow", "edit", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(root, "created.txt"))
	if err != nil || string(data) != "created" {
		t.Fatalf("file=%q err=%v", data, err)
	}
}

func TestAgentPromptMaxStepsAndMissingModel(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "call-1", Name: "read_file", Arguments: json.RawMessage(`{"path":"missing"}`)}, {Type: conn.Final, Status: conn.Completed}}}})
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "hello", "--json"}, &stdout, &stderr, localizer{}, home); code != 2 {
		t.Fatalf("missing model code=%d", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runAgent([]string{"--prompt", "hello", "--model", "fake-model", "--max-steps", "1", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 || !bytes.Contains(stdout.Bytes(), []byte(`"status":"max_steps"`)) {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
}

func TestAgentPromptUsageAndConnectionErrors(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{{Err: &conn.Error{Category: conn.UsageLimit, Code: "subscription_sharing_usage_limit_exceeded"}}})
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "hello", "--model", "fake-model", "--json"}, &stdout, &stderr, localizer{}, home); code != 6 || !strings.Contains(stderr.String(), "https://chatgpt.com/settings/usage") || !bytes.Contains(stdout.Bytes(), []byte(`"status":"failed"`)) {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	var noConnectionOut, noConnectionErr bytes.Buffer
	if code := runAgent([]string{"--prompt", "hello", "--model", "fake-model"}, &noConnectionOut, &noConnectionErr, localizer{}, t.TempDir()); code != 4 {
		t.Fatalf("no connection code=%d", code)
	}
}

func TestAgentPromptUsageValidation(t *testing.T) {
	for _, args := range [][]string{{"--prompt", ""}, {"--prompt", "hi", "--allow", "unknown"}, {"--prompt", "hi", "--max-steps", "0"}, {"--prompt", "hi", "--max-steps", "201"}, {"--prompt", "hi", "--max-steps", "1garbage"}} {
		var stdout, stderr bytes.Buffer
		if code := runAgent(args, &stdout, &stderr, localizer{}, t.TempDir()); code != 2 {
			t.Fatalf("args=%q code=%d", args, code)
		}
	}
	oldTerminal := setupInputIsTerminal
	defer func() { setupInputIsTerminal = oldTerminal }()
	setupInputIsTerminal = func() bool { return false }
	var stdout, stderr bytes.Buffer
	if code := runAgent(nil, &stdout, &stderr, localizer{}, t.TempDir()); code != 2 {
		t.Fatalf("no terminal code=%d", code)
	}
}

func TestAgentPromptRetriesUnauthorizedWithRotatedToken(t *testing.T) {
	home := t.TempDir()
	store := openai.NewStore(home)
	if err := store.Save(openai.Credential{ClientID: "test-client", Subject: "test-subject", AccessToken: "old-token", RefreshToken: "old-refresh", AccessExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	var refreshes int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refreshes++
		_ = json.NewEncoder(w).Encode(openai.TokenResponse{AccessToken: "new-token", RefreshToken: "new-refresh", ExpiresIn: 3600})
	}))
	defer server.Close()
	oldConnection, oldDiscover, oldContext := agentConnection, agentDiscover, agentContext
	defer func() { agentConnection, agentDiscover, agentContext = oldConnection, oldDiscover, oldContext }()
	agentDiscover = func(context.Context, string, *http.Client) (openai.Discovery, error) {
		return openai.Discovery{TokenEndpoint: server.URL}, nil
	}
	agentContext = func(_ context.Context, cwd, repo string) (wsctx.Result, error) {
		return wsctx.Result{Mode: "generic", CWD: cwd}, nil
	}
	oldModel := fake.New(nil, []fake.Step{{Err: &conn.Error{Category: conn.LoginRequired, Code: "unauthorized"}}})
	newModel := fake.New(nil, []fake.Step{{Events: []conn.Event{{Type: conn.TextDelta, Text: "recovered"}, {Type: conn.Final, Status: conn.Completed}}}})
	agentConnection = func(token string) conn.Connection {
		if token == "old-token" {
			return oldModel
		}
		if token == "new-token" {
			return newModel
		}
		t.Errorf("unexpected token")
		return newModel
	}
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "hello", "--model", "fake-model"}, &stdout, &stderr, localizer{}, home); code != 0 || refreshes != 1 || !strings.Contains(stdout.String(), "recovered") {
		t.Fatalf("code=%d refreshes=%d stdout=%s stderr=%s", code, refreshes, stdout.String(), stderr.String())
	}
}
