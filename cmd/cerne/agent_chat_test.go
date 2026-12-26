package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

func TestAgentInteractiveExitAndEOF(t *testing.T) {
	oldInput, oldTerminal := setupInput, setupInputIsTerminal
	defer func() { setupInput, setupInputIsTerminal = oldInput, oldTerminal }()
	setupInputIsTerminal = func() bool { return true }
	setupInput = func() io.Reader { return strings.NewReader("/exit\n") }
	if status := runAgent(nil, &bytes.Buffer{}, &bytes.Buffer{}, localizer{}, t.TempDir()); status != 0 {
		t.Fatal(status)
	}
}

// TestAgentInteractiveKeepsUnknownCommandsFromTheModel (spec 043): /model is answered locally; a path is a message.
func TestAgentInteractiveKeepsUnknownCommandsFromTheModel(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{{Events: []conn.Event{{Type: conn.TextDelta, Text: "ok"}, {Type: conn.Final, Status: conn.Completed}}}})
	if err := os.WriteFile(filepath.Join(home, ".cerne", "agent", "default-model"), []byte("fake-model"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldInput, oldTerminal := setupInput, setupInputIsTerminal
	defer func() { setupInput, setupInputIsTerminal = oldInput, oldTerminal }()
	setupInputIsTerminal = func() bool { return true }
	setupInput = func() io.Reader { return strings.NewReader("/modle\n/tmp/a.go is empty\n/exit\n") }
	var stdout, stderr bytes.Buffer
	if status := runAgent([]string{"--role", "assistant"}, &stdout, &stderr, localizer{}, home); status != 0 {
		t.Fatalf("code=%d stderr=%s", status, stderr.String())
	}
	if !strings.Contains(stderr.String(), "Unknown command /modle. /help lists the commands.") {
		t.Fatalf("stderr=%s", stderr.String())
	}
	sessions, _ := session.List(filepath.Join(home, ".cerne", "agent", "sessions"))
	log, _ := os.ReadFile(filepath.Join(home, ".cerne", "agent", "sessions", sessions[0].ID+".jsonl"))
	if bytes.Contains(log, []byte(`"text":"/modle"`)) || !bytes.Contains(log, []byte(`"text":"/tmp/a.go is empty"`)) {
		t.Fatalf("log=%s", log)
	}
}

func TestAgentInteractiveAsksBeforeShellAndKeepsSessionApproval(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "one", Name: "shell", Arguments: json.RawMessage(`{"command":"echo one"}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "two", Name: "shell", Arguments: json.RawMessage(`{"command":"echo two"}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Events: []conn.Event{{Type: conn.TextDelta, Text: "done"}, {Type: conn.Final, Status: conn.Completed}}},
	})
	if err := os.WriteFile(filepath.Join(home, ".cerne", "agent", "default-model"), []byte("fake-model"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldInput, oldTerminal := setupInput, setupInputIsTerminal
	defer func() { setupInput, setupInputIsTerminal = oldInput, oldTerminal }()
	setupInputIsTerminal = func() bool { return true }
	setupInput = func() io.Reader { return strings.NewReader("do it\na\n/exit\n") }
	var stdout, stderr bytes.Buffer
	if status := runAgent([]string{"--role", "assistant"}, &stdout, &stderr, localizer{}, home); status != 0 {
		t.Fatalf("code=%d stderr=%s", status, stderr.String())
	}
	if !strings.Contains(stderr.String(), "echo one") || strings.Contains(stderr.String(), "echo two") {
		t.Fatalf("approval display=%s", stderr.String())
	}
	sessions, err := session.List(filepath.Join(home, ".cerne", "agent", "sessions"))
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions=%#v err=%v", sessions, err)
	}
	log, err := os.ReadFile(filepath.Join(home, ".cerne", "agent", "sessions", sessions[0].ID+".jsonl"))
	if err != nil || !bytes.Contains(log, []byte(`"source":"user"`)) || bytes.Contains(log, []byte(`"decision":"refused"`)) || bytes.Count(log, []byte(`"status":"succeeded"`)) != 2 {
		t.Fatalf("log=%s err=%v", log, err)
	}
}

func TestAgentInteractiveEditUsesReadFromPreviousTurn(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "code.txt"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldCWD := mustCWD
	mustCWD = func() string { return root }
	defer func() { mustCWD = oldCWD }()
	home := promptTestSetup(t, []fake.Step{
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "read-1", Name: "read_file", Arguments: json.RawMessage(`{"path":"code.txt"}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "edit-1", Name: "edit_file", Arguments: json.RawMessage(`{"path":"code.txt","old_text":"old","new_text":"new"}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	if err := os.WriteFile(filepath.Join(home, ".cerne", "agent", "default-model"), []byte("fake-model"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldInput, oldTerminal := setupInput, setupInputIsTerminal
	defer func() { setupInput, setupInputIsTerminal = oldInput, oldTerminal }()
	setupInputIsTerminal = func() bool { return true }
	setupInput = func() io.Reader { return strings.NewReader("read\nedit\ny\n/exit\n") }
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--role", "assistant"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(root, "code.txt"))
	if err != nil || string(data) != "new\n" {
		t.Fatalf("file=%q err=%v", data, err)
	}
}

// TestAgentChatCommands (spec 043): the slash commands answer without reaching the model, and /model is logged.
func TestAgentChatCommands(t *testing.T) {
	home := promptTestSetup(t, nil)
	var requests []conn.Request
	answer := func(text string) fake.Step {
		return fake.Step{Check: func(r conn.Request) error { requests = append(requests, r); return nil }, Events: []conn.Event{{Type: conn.TextDelta, Text: text}, {Type: conn.Final, Status: conn.Completed}}}
	}
	model := fake.New([]conn.Model{{Slug: "fake-model"}, {Slug: "other"}}, []fake.Step{answer("first"), answer("second")})
	agentConnection = func(string) conn.Connection { return model }
	if err := os.WriteFile(filepath.Join(home, ".cerne", "agent", "default-model"), []byte("fake-model"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldInput, oldTerminal := setupInput, setupInputIsTerminal
	defer func() { setupInput, setupInputIsTerminal = oldInput, oldTerminal }()
	setupInputIsTerminal = func() bool { return true }
	setupInput = func() io.Reader {
		return strings.NewReader("/status\n/model\n/usage\nhello\n/model missing\n/model other\n/compact\n/copy\n/usage\nagain\n/new\n/status\n/exit\n")
	}
	var stdout, stderr bytes.Buffer
	if status := runAgent([]string{"--role", "assistant"}, &stdout, &stderr, localizer{}, home); status != 0 {
		t.Fatalf("code=%d stderr=%s", status, stderr.String())
	}
	out := stderr.String()
	for _, want := range []string{"No session yet", "Model: fake-model\n", "In use: fake-model.", "model missing is not offered", "Model: other, from your next message.", "nothing to compact yet", "Copied the last answer", "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("first")), "Tokens: ", "closed; resume it with /resume"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if len(requests) != 2 || requests[0].Model != "fake-model" || requests[1].Model != "other" {
		t.Fatalf("requests %+v", requests)
	}
	sessions, _ := session.List(filepath.Join(home, ".cerne", "agent", "sessions"))
	log, _ := os.ReadFile(filepath.Join(home, ".cerne", "agent", "sessions", sessions[0].ID+".jsonl"))
	if !bytes.Contains(log, []byte(`"type":"model_changed"`)) || bytes.Contains(log, []byte(`"text":"/`)) {
		t.Fatalf("log=%s", log)
	}
}

// TestAgentChatResumeOpensAnotherSession: /resume ID closes the open session and continues the other one.
func TestAgentChatResumeOpensAnotherSession(t *testing.T) {
	step := fake.Step{Events: []conn.Event{{Type: conn.TextDelta, Text: "ok"}, {Type: conn.Final, Status: conn.Completed}}}
	home := promptTestSetup(t, []fake.Step{step, step, step})
	if err := os.WriteFile(filepath.Join(home, ".cerne", "agent", "default-model"), []byte("fake-model"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldInput, oldTerminal := setupInput, setupInputIsTerminal
	defer func() { setupInput, setupInputIsTerminal = oldInput, oldTerminal }()
	setupInputIsTerminal = func() bool { return true }
	run := func(input string) string {
		setupInput = func() io.Reader { return strings.NewReader(input) }
		var stdout, stderr bytes.Buffer
		if status := runAgent([]string{"--role", "assistant"}, &stdout, &stderr, localizer{}, home); status != 0 {
			t.Fatalf("code=%d stderr=%s", status, stderr.String())
		}
		return stderr.String()
	}
	run("first\n/exit\n")
	sessions, _ := session.List(filepath.Join(home, ".cerne", "agent", "sessions"))
	id := sessions[0].ID
	out := run("other\n/resume " + id + "\n/status\n/resume nothing\n/exit\n")
	if !strings.Contains(out, "Session: "+id) || !strings.Contains(out, "Session nothing was not found") {
		t.Fatalf("out=%s", out)
	}
}
