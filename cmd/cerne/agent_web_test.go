package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

// webSteps asks for one page and checks what came back from the previous call, if any.
func webSteps(offered *[]string, result *string) []fake.Step {
	call := fake.Step{Check: func(request conn.Request) error {
		for _, tool := range request.Tools {
			*offered = append(*offered, tool.Name)
		}
		return nil
	}, Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "w1", Name: "web_fetch", Arguments: json.RawMessage(`{"url":"https://docs.example.invalid/page"}`)}, {Type: conn.Final, Status: conn.Completed}}}
	answer := fake.Step{Check: func(request conn.Request) error {
		*result = request.Items[len(request.Items)-1].Output
		return nil
	}, Events: []conn.Event{{Type: conn.TextDelta, Text: "done"}, {Type: conn.Final, Status: conn.Completed}}}
	return []fake.Step{call, answer}
}

func webApproval(t *testing.T, home, stdout string) map[string]string {
	t.Helper()
	var result struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal([]byte(stdout), &result)
	events, _, _ := session.Read(filepath.Join(home, ".cerne", "agent", "sessions", result.SessionID+".jsonl"))
	for _, event := range events {
		var data map[string]string
		if event.Type == "approval" && json.Unmarshal(event.Data, &data) == nil && data["host"] != "" {
			return data
		}
	}
	t.Fatalf("no web approval in %s", result.SessionID)
	return nil
}

func TestAgentWebFetchNeedsAHostApprovalWithoutATerminal(t *testing.T) {
	var offered []string
	var result string
	home := promptTestSetup(t, webSteps(&offered, &result))
	project := t.TempDir()
	useAgentCWD(t, project)
	writeAgentRole(t, filepath.Join(project, ".cerne", "roles"), "web-reader", "---\ndescription: Reads the web.\nweb: true\n---\nRead pages.")
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "read it", "--model", "m", "--role", "web-reader", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if !slices.Contains(offered, "web_fetch") || !strings.Contains(result, "web-host-not-approved") || !strings.Contains(result, "--allow-host docs.example.invalid") {
		t.Fatalf("offered=%v result=%s", offered, result)
	}
	if approval := webApproval(t, home, stdout.String()); approval["host"] != "docs.example.invalid" || approval["decision"] != "refused" || approval["tool"] != "web_fetch" {
		t.Fatal(approval)
	}
}

func TestAgentWebFetchHostFlags(t *testing.T) {
	for _, flag := range [][]string{{"--allow-host", "DOCS.example.invalid"}, {"--allow-web"}} {
		var offered []string
		var result string
		home := promptTestSetup(t, webSteps(&offered, &result))
		project := t.TempDir()
		useAgentCWD(t, project)
		writeAgentRole(t, filepath.Join(project, ".cerne", "roles"), "web-reader", "---\ndescription: Reads the web.\nweb: true\n---\nRead pages.")
		var stdout, stderr bytes.Buffer
		args := append([]string{"--prompt", "read it", "--model", "m", "--role", "web-reader", "--json"}, flag...)
		if code := runAgent(args, &stdout, &stderr, localizer{}, home); code != 0 {
			t.Fatalf("%v: code=%d stderr=%s", flag, code, stderr.String())
		}
		// Approved, so the fetch itself runs and fails on the unresolvable name.
		if strings.Contains(result, "web-host-not-approved") || !strings.Contains(result, "web-") {
			t.Fatalf("%v: result=%s", flag, result)
		}
		if approval := webApproval(t, home, stdout.String()); approval["decision"] != "approved_for_session" || approval["source"] != "flag" {
			t.Fatal(flag, approval)
		}
	}
}

func TestAgentWebFetchOnlyForWebRoles(t *testing.T) {
	var offered []string
	home := promptTestSetup(t, []fake.Step{{Check: func(request conn.Request) error {
		for _, tool := range request.Tools {
			offered = append(offered, tool.Name)
		}
		return nil
	}, Events: []conn.Event{{Type: conn.TextDelta, Text: "ok"}, {Type: conn.Final, Status: conn.Completed}}}})
	useAgentCWD(t, t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "x", "--model", "m", "--role", "explorer", "--json", "--allow-web"}, &stdout, &stderr, localizer{}, home); code != 0 || slices.Contains(offered, "web_fetch") {
		t.Fatalf("code=%d offered=%v", code, offered)
	}
	if code := runAgent([]string{"--prompt", "x", "--model", "m", "--allow-host", "https://x.com"}, &stdout, &stderr, localizer{}, home); code != 2 {
		t.Fatal(code)
	}
}

func TestApprovalQuestionForAHost(t *testing.T) {
	question, choice := approvalQuestion(harnessagent.Agent{Role: "researcher", Depth: 1}, "web_fetch", []byte(`{"host":"docs.example.com"}`), "/tmp")
	if !strings.HasSuffix(question, "Allow reading docs.example.com? [y/N]: ") || len(choice.Options) != 2 || choice.Options[0].Key != "y" || choice.Options[1].Key != "n" {
		t.Fatal(question, choice)
	}
}
