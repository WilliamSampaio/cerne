//go:build !windows

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

// syncBuffer lets the test read what the command wrote while it runs.
type syncBuffer struct {
	mu  chan struct{}
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu <- struct{}{}
	defer func() { <-b.mu }()
	return b.buf.Write(p)
}
func (b *syncBuffer) String() string {
	b.mu <- struct{}{}
	defer func() { <-b.mu }()
	return b.buf.String()
}

func TestAgentCtrlCAtApprovalRefusesAndStopsTheTurn(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "one", Name: "shell", Arguments: json.RawMessage(`{"command":"echo SHOULD_NOT_RUN"}`)}, {Type: conn.Final, Status: conn.Completed}}},
	})
	useAgentCWD(t, t.TempDir())
	if err := os.WriteFile(filepath.Join(home, ".cerne", "agent", "default-model"), []byte("fake-model"), 0o600); err != nil {
		t.Fatal(err)
	}
	reader, writer := io.Pipe()
	oldInput, oldTerminal := setupInput, setupInputIsTerminal
	defer func() { setupInput, setupInputIsTerminal = oldInput, oldTerminal }()
	setupInputIsTerminal = func() bool { return true }
	setupInput = func() io.Reader { return reader }
	stderr := &syncBuffer{mu: make(chan struct{}, 1)}
	finished := make(chan int, 1)
	go func() {
		finished <- runAgent([]string{"--role", "assistant"}, &bytes.Buffer{}, stderr, localizer{}, home)
	}()
	if _, err := io.WriteString(writer, "run it\n"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(stderr.String(), "Approve?") {
		if time.Now().After(deadline) {
			t.Fatalf("no question: %s", stderr.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	for !strings.Contains(stderr.String(), "Interrupted turn") {
		if time.Now().After(deadline) {
			t.Fatalf("turn not interrupted: %s", stderr.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := io.WriteString(writer, "/exit\n"); err != nil {
		t.Fatal(err)
	}
	if code := <-finished; code != 0 {
		t.Fatalf("code=%d", code)
	}
	sessions, _ := session.List(filepath.Join(home, ".cerne", "agent", "sessions"))
	log, _ := os.ReadFile(filepath.Join(home, ".cerne", "agent", "sessions", sessions[0].ID+".jsonl"))
	if !bytes.Contains(log, []byte(`"decision":"refused"`)) || bytes.Contains(log, []byte("tool_call_started")) || !bytes.Contains(log, []byte(`"outcome":"interrupted"`)) {
		t.Fatalf("log=%s", log)
	}
}
