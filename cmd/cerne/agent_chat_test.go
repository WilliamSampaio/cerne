package main

import (
	"bytes"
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
	setupInput = func() io.Reader { return strings.NewReader("/model\n/tmp/a.go is empty\n/exit\n") }
	var stdout, stderr bytes.Buffer
	if status := runAgent([]string{"--role", "assistant"}, &stdout, &stderr, localizer{}, home); status != 0 {
		t.Fatalf("code=%d stderr=%s", status, stderr.String())
	}
	if !strings.Contains(stderr.String(), "Unknown command /model. Commands: /exit") {
		t.Fatalf("stderr=%s", stderr.String())
	}
	sessions, _ := session.List(filepath.Join(home, ".cerne", "agent", "sessions"))
	log, _ := os.ReadFile(filepath.Join(home, ".cerne", "agent", "sessions", sessions[0].ID+".jsonl"))
	if bytes.Contains(log, []byte(`"text":"/model"`)) || !bytes.Contains(log, []byte(`"text":"/tmp/a.go is empty"`)) {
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
