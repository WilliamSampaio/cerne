package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

func writeAgentRole(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func useAgentCWD(t *testing.T, dir string) {
	old := mustCWD
	t.Cleanup(func() { mustCWD = old })
	mustCWD = func() string { return dir }
}

func TestAgentRolesListsOriginsAndInvalidFiles(t *testing.T) {
	home, project := promptTestSetup(t, nil), t.TempDir()
	useAgentCWD(t, project)
	writeAgentRole(t, filepath.Join(project, ".cerne", "roles"), "todo", "---\ndescription: Lists TODO comments.\nmodel: small\n---\nFind TODOs.")
	writeAgentRole(t, filepath.Join(project, ".cerne", "roles"), "bad", "---\ndescription: x\ncolor: red\n---\nx")
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"roles"}, &stdout, &stderr, localizer{}, home); code != 0 || !strings.Contains(stdout.String(), "todo") || !strings.Contains(stdout.String(), "reviewer") || !strings.Contains(stderr.String(), "role-key-unknown") {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	if code := runAgent([]string{"roles", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatal(code)
	}
	var listed struct {
		SchemaVersion int `json:"schema_version"`
		Roles         []struct {
			Name, Origin, Access, Model string
			Path                        *string
		}
		Invalid []struct{ Path, Code string }
	}
	if err := json.Unmarshal(stdout.Bytes(), &listed); err != nil || listed.SchemaVersion != 1 || len(listed.Invalid) != 1 || listed.Invalid[0].Code != "role-key-unknown" {
		t.Fatalf("%s %v", stdout.String(), err)
	}
	origins := map[string]string{}
	for _, role := range listed.Roles {
		origins[role.Name] = role.Origin
		if role.Origin == "builtin" && role.Path != nil {
			t.Errorf("builtin %s has a path", role.Name)
		}
	}
	if origins["todo"] != "project" || origins["assistant"] != "builtin" || origins["explorer"] != "builtin" {
		t.Fatalf("origins=%v", origins)
	}
}

func TestAgentRoleFlagErrors(t *testing.T) {
	home := promptTestSetup(t, nil)
	useAgentCWD(t, t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "x", "--model", "m", "--role", "nobody"}, &stdout, &stderr, localizer{}, home); code != 3 || !strings.Contains(stderr.String(), "agent-role-not-found") {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if code := runAgent([]string{"--prompt", "x", "--resume", "abc", "--role", "explorer"}, &stdout, &stderr, localizer{}, home); code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestAgentSessionUsesTheRole(t *testing.T) {
	var offered []string
	home := promptTestSetup(t, []fake.Step{
		{Check: func(request conn.Request) error {
			for _, tool := range request.Tools {
				offered = append(offered, tool.Name)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.TextDelta, Text: "ok"}, {Type: conn.Final, Status: conn.Completed}}},
		{Events: []conn.Event{{Type: conn.TextDelta, Text: "ok"}, {Type: conn.Final, Status: conn.Completed}}},
	})
	useAgentCWD(t, t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "look", "--model", "m", "--role", "explorer", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if slices.Contains(offered, "edit_file") || slices.Contains(offered, "shell") || !slices.Contains(offered, "read_file") || !slices.Contains(offered, "delegate") {
		t.Fatalf("explorer offered %v", offered)
	}
	var result struct {
		Role      string
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(stdout.Bytes(), &result)
	if result.Role != "explorer" {
		t.Fatalf("result=%s", stdout.String())
	}
	stdout.Reset()
	if code := runAgent([]string{"--prompt", "hello", "--model", "m", "--role", "assistant", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatal(code)
	}
	_ = json.Unmarshal(stdout.Bytes(), &result)
	events, _, _ := session.Read(filepath.Join(home, ".cerne", "agent", "sessions", result.SessionID+".jsonl"))
	var started struct {
		Role, Access string
		Limits       map[string]int
	}
	_ = json.Unmarshal(events[0].Data, &started)
	if result.Role != "assistant" || started.Role != "assistant" || started.Access != "write" || started.Limits["max_depth"] != 2 || started.Limits["subagent_timeout_s"] != 900 {
		t.Fatalf("result=%+v started=%s", result, events[0].Data)
	}
}

func TestAgentFindsRolesAtTheWorkspaceRoot(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{{Check: func(request conn.Request) error {
		if !strings.HasPrefix(request.Instructions, "Count the TODOs.") {
			t.Errorf("instructions=%q", request.Instructions)
		}
		return nil
	}, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}}})
	workspace := t.TempDir()
	repo := filepath.Join(workspace, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	writeAgentRole(t, filepath.Join(workspace, ".cerne", "roles"), "todo", "---\ndescription: Lists TODOs.\n---\nCount the TODOs.")
	agentContext = func(context.Context, string, string) (wsctx.Result, error) {
		return wsctx.Result{Mode: "workspace", Root: workspace, CWD: repo}, nil
	}
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "x", "--model", "m", "--role", "todo"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
}

func TestAgentDelegatesWithTheRoleClassAndSumsUsage(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{
		{Check: func(request conn.Request) error {
			if request.Model != "main-model" {
				t.Errorf("main model=%s", request.Model)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "d1", Name: "delegate", Arguments: json.RawMessage(`{"role":"explorer","task":"find it"}`)}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 5}}}},
		{Check: func(request conn.Request) error {
			if request.Model != "class-default" {
				t.Errorf("subagent model=%s", request.Model)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.TextDelta, Text: "here"}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 7}}}},
		{Events: []conn.Event{{Type: conn.TextDelta, Text: "done"}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 11}}}},
	})
	useAgentCWD(t, t.TempDir())
	if err := os.WriteFile(filepath.Join(home, ".cerne", "agent", "default-model"), []byte("class-default"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "go", "--model", "main-model", "--role", "assistant", "--json", "--max-agents", "16", "--max-depth", "3", "--subagent-timeout", "2h"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	var result struct {
		Role      string
		Subagents struct{ Total, Failed int }
		Usage     conn.Usage
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || result.Role != "assistant" || result.Subagents.Total != 1 || result.Usage.InputTokens != 23 {
		t.Fatalf("%s %v", stdout.String(), err)
	}
}

func TestAgentLimitFlagsAndHelp(t *testing.T) {
	for _, args := range [][]string{{"--max-depth", "4"}, {"--max-agents", "17"}, {"--subagent-timeout", "3h"}, {"--subagent-timeout", "30s"}, {"--max-steps", "201"}} {
		if _, code := parseAgentOptions(args, &bytes.Buffer{}); code != 2 {
			t.Errorf("%v accepted", args)
		}
	}
	var stdout bytes.Buffer
	runAgent([]string{"--help"}, &stdout, &bytes.Buffer{}, localizer{}, t.TempDir())
	for _, option := range []string{"agent roles", "--role", "--max-depth", "--max-agents", "--subagent-timeout"} {
		if !strings.Contains(stdout.String(), option) {
			t.Errorf("help lacks %s", option)
		}
	}
}
