package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

func classesTestSetup(t *testing.T, steps []fake.Step) string {
	t.Helper()
	home := promptTestSetup(t, nil)
	model := fake.New([]conn.Model{{Slug: "big"}, {Slug: "tiny"}, {Slug: "mid"}}, steps)
	agentConnection = func(string) conn.Connection { return model }
	agentContext = func(_ context.Context, cwd, _ string) (wsctx.Result, error) {
		return wsctx.Result{Mode: "generic", CWD: cwd}, nil
	}
	useAgentCWD(t, t.TempDir())
	return home
}

func TestAgentModelsBindsClasses(t *testing.T) {
	home := classesTestSetup(t, nil)
	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := runAgent(append([]string{"models"}, args...), &stdout, &stderr, localizer{}, home)
		return code, stdout.String(), stderr.String()
	}
	if code, _, _ := run("--set", "mid"); code != 0 {
		t.Fatal(code)
	}
	if code, _, _ := run("--set", "tiny", "--class", "small"); code != 0 {
		t.Fatal(code)
	}
	if code, _, _ := run("--set", "gone", "--class", "large"); code != 3 {
		t.Fatalf("unavailable model code=%d", code)
	}
	if code, _, _ := run("--set", "big", "--class", "huge"); code != 2 {
		t.Fatalf("bad class code=%d", code)
	}
	code, stdout, _ := run("--json")
	var listed struct {
		Default string
		Classes map[string]*string
	}
	if err := json.Unmarshal([]byte(stdout), &listed); code != 0 || err != nil || listed.Default != "mid" || *listed.Classes["default"] != "mid" || *listed.Classes["small"] != "tiny" || listed.Classes["large"] != nil {
		t.Fatalf("%s %v", stdout, err)
	}
	if _, text, _ := run(); !strings.Contains(text, "Classes  small tiny · default mid\nchatgpt · 3 models\n") || !strings.Contains(text, "  tiny  small\n") || !strings.Contains(text, "  mid  default\n") {
		t.Fatalf("text=%s", text)
	}
}

func TestAgentUsesClassModelsAndFallsBackToDefault(t *testing.T) {
	var models []string
	record := func(request conn.Request) error { models = append(models, request.Model); return nil }
	home := classesTestSetup(t, []fake.Step{
		{Check: record, Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "d1", Name: "delegate", Arguments: json.RawMessage(`{"role":"explorer","task":"look"}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: record, Events: []conn.Event{{Type: conn.TextDelta, Text: "found"}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: record, Events: []conn.Event{{Type: conn.TextDelta, Text: "done"}, {Type: conn.Final, Status: conn.Completed}}},
	})
	store := openai.NewStore(home)
	if err := store.SetClass("default", "mid"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetClass("small", "retired"); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "go", "--role", "reviewer"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if strings.Join(models, ",") != "mid,mid,mid" || !strings.Contains(stderr.String(), "retired for class small is unavailable") {
		t.Fatalf("models=%v stderr=%s", models, stderr.String())
	}
}

func TestAgentWithoutAValidDefaultModelDoesNotStart(t *testing.T) {
	home := classesTestSetup(t, nil)
	if err := openai.NewStore(home).SetClass("default", "retired"); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "go"}, &stdout, &stderr, localizer{}, home); code != 3 || !strings.Contains(stderr.String(), "agent-model-unavailable") {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
}
