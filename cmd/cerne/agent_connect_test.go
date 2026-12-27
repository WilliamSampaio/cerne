package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/chat"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/providers"
)

const testKey = "nv-secret-123"

// chatServer answers /models and, in order, the scripted SSE replies; it refuses other keys.
func chatServer(t *testing.T, replies ...string) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"error":{"message":"bad key"}}`)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/models") {
			fmt.Fprint(w, `{"data":[{"id":"nvidia/nemo","context_length":131072}]}`)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if len(replies) == 0 {
			t.Errorf("unexpected request")
			w.WriteHeader(500)
			return
		}
		fmt.Fprint(w, replies[0])
		replies = replies[1:]
	}))
	t.Cleanup(s.Close)
	return s
}

func connectTestSetup(t *testing.T, nvidiaBase string) string {
	t.Helper()
	home := promptTestSetup(t, nil)
	old, oldInput := agentProviderConnection, agentKeyInput
	t.Cleanup(func() { agentProviderConnection, agentKeyInput = old, oldInput })
	agentProviderConnection = func(p providers.Provider, key string) (conn.Connection, error) {
		if p.Name == "nvidia" {
			return chat.New(nvidiaBase, key, nil), nil
		}
		return old(p, key)
	}
	return home
}

func agentCall(home, input string, args ...string) (int, string, string) {
	agentKeyInput = func() io.Reader { return strings.NewReader(input) }
	var stdout, stderr bytes.Buffer
	code := runAgent(args, &stdout, &stderr, localizer{}, home)
	return code, stdout.String(), stderr.String()
}

func sseReply(chunks ...string) string {
	var b strings.Builder
	for _, c := range chunks {
		b.WriteString("data: " + c + "\n\n")
	}
	return b.String() + "data: [DONE]\n\n"
}

func TestAgentConnectNvidiaSavesKeyAndDisconnects(t *testing.T) {
	server := chatServer(t)
	home := connectTestSetup(t, server.URL)
	if code, _, stderr := agentCall(home, "", "connect", "nvidia", testKey); code != 2 || !strings.Contains(stderr, "never an argument") {
		t.Fatalf("key as argument: %d %s", code, stderr)
	}
	if code, _, stderr := agentCall(home, "wrong-key\n", "connect", "nvidia"); code != 4 || strings.Contains(stderr, "wrong-key") {
		t.Fatalf("bad key: %d %s", code, stderr)
	}
	keyPath := filepath.Join(home, ".cerne", "agent", "keys", "nvidia")
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatal("refused key was saved")
	}
	code, stdout, stderr := agentCall(home, testKey+"\n", "connect", "nvidia")
	if code != 0 || !strings.Contains(stdout, "Connected nvidia: 1 models") || strings.Contains(stdout+stderr, testKey) {
		t.Fatalf("%d %s %s", code, stdout, stderr)
	}
	if data, err := os.ReadFile(keyPath); err != nil || string(data) != testKey {
		t.Fatal(err)
	}
	if code, stdout, _ := agentCall(home, "", "models", "--json"); code != 0 || !strings.Contains(stdout, `"slug":"nvidia:nvidia/nemo","context_window":131072`) {
		t.Fatalf("%d %s", code, stdout)
	}
	if code, _, _ := agentCall(home, "", "disconnect", "nvidia"); code != 0 {
		t.Fatal(code)
	}
	if code, _, _ := agentCall(home, "", "disconnect", "nvidia"); code != 3 {
		t.Fatal("second disconnect", code)
	}
}

func TestAgentCustomProviderRunsATurnWithoutChatGPT(t *testing.T) {
	server := chatServer(t,
		sseReply(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"delegate","arguments":"{\"role\":\"explorer\",\"task\":\"look\"}"}}]}}]}`, `{"choices":[],"usage":{"prompt_tokens":5,"completion_tokens":2}}`),
		sseReply(`{"choices":[{"delta":{"content":"found it"}}]}`),
		sseReply(`{"choices":[{"delta":{"content":"all done"}}]}`, `{"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":3}}`),
	)
	home := connectTestSetup(t, "unused")
	if err := openai.NewStore(home).RemoveTokens("test-client"); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := agentCall(home, testKey+"\n", "connect", "meu", "--base-url", "http://example.com/v1"); code != 2 {
		t.Fatalf("http outside localhost: %d %s", code, stderr)
	}
	if code, _, stderr := agentCall(home, testKey+"\n", "connect", "meu", "--base-url", server.URL+"/v1"); code != 0 {
		t.Fatalf("%d %s", code, stderr)
	}
	code, stdout, stderr := agentCall(home, "", "--prompt", "go", "--model", "meu:nvidia/nemo", "--role", "assistant", "--json")
	if code != 0 {
		t.Fatalf("%d %s %s", code, stdout, stderr)
	}
	var result struct {
		FinalText string `json:"final_text"`
		SessionID string `json:"session_id"`
		Usage     map[string]any
		Subagents map[string]int
	}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil || result.FinalText != "all done" || result.Subagents["total"] != 1 || result.Usage["usage_known"] != false {
		t.Fatalf("%s %v", stdout, err)
	}
	log, err := os.ReadFile(filepath.Join(home, ".cerne", "agent", "sessions", result.SessionID+".jsonl"))
	if err != nil || !strings.Contains(string(log), `"provider":"meu"`) || strings.Contains(string(log)+stdout+stderr, testKey) {
		t.Fatalf("log: %v", err)
	}
	if code, _, _ := agentCall(home, "", "disconnect", "meu"); code != 0 {
		t.Fatal(code)
	}
	if _, ok, _ := providers.NewStore(home).Find("meu"); ok {
		t.Fatal("custom provider kept")
	}
}

func TestAgentClassOnAnotherProvider(t *testing.T) {
	var models []string
	record := func(r conn.Request) error { models = append(models, r.Model); return nil }
	home := classesTestSetup(t, []fake.Step{
		{Check: record, Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "d1", Name: "delegate", Arguments: json.RawMessage(`{"role":"explorer","task":"look"}`)}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 10, OutputTokens: 1}}}},
		{Check: record, Events: []conn.Event{{Type: conn.TextDelta, Text: "done"}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 20, OutputTokens: 2}}}},
	})
	for _, name := range []string{"NVIDIA_API_KEY", "ANTHROPIC_API_KEY"} {
		t.Setenv(name, "")
	}
	nvidia := fake.New([]conn.Model{{Slug: "nemo"}}, []fake.Step{{Check: record, Events: []conn.Event{{Type: conn.TextDelta, Text: "found"}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 100, OutputTokens: 10}}}}})
	old := agentProviderConnection
	t.Cleanup(func() { agentProviderConnection = old })
	agentProviderConnection = func(providers.Provider, string) (conn.Connection, error) { return nvidia, nil }
	store := openai.NewStore(home)
	if err := store.SetClass("default", "mid"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetClass("small", "nvidia:nemo"); err != nil {
		t.Fatal(err)
	}
	// Not connected: the class falls back to the default with a warning.
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"models"}, &stdout, &stderr, localizer{}, home); code != 0 || strings.Contains(stdout.String(), "  nvidia:") || strings.Contains(stdout.String(), "nvidia ·") {
		t.Fatalf("%d %s", code, stdout.String())
	}
	if err := providers.NewStore(home).SaveKey("nvidia", "k"); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runAgent([]string{"--prompt", "go", "--role", "reviewer", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if strings.Join(models, ",") != "mid,nemo,mid" || !strings.Contains(stdout.String(), `"input_tokens":130`) {
		t.Fatalf("models=%v stdout=%s", models, stdout.String())
	}
}
