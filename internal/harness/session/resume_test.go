package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResumeMarksUnfinishedCallWithoutReexecuting(t *testing.T) {
	dir := t.TempDir()
	log, err := Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	for _, entry := range []struct {
		kind string
		data any
	}{{"session_started", map[string]any{"cwd": cwd, "model": "test", "instructions": "fixed"}}, {"user_message", map[string]any{"text": "first"}}, {"model_response", map[string]any{"status": "completed", "items": []any{map[string]any{"type": "tool_call", "call_id": "a", "name": "shell", "arguments": map[string]any{"command": "echo hi"}}}}}, {"tool_call_started", map[string]any{"call_id": "a", "name": "shell"}}} {
		if err := log.Append(entry.kind, 1, entry.data); err != nil {
			t.Fatal(err)
		}
	}
	path := log.Path
	log.Close()
	resumed, projection, err := Resume(path)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	if projection.Instructions != "fixed" || len(projection.Items) == 0 || projection.Items[len(projection.Items)-1].Output != "interrupted" {
		t.Fatalf("%#v", projection)
	}
	events, _, err := Read(path)
	if err != nil || events[len(events)-1].Type != "session_resumed" {
		t.Fatalf("%v %v", events, err)
	}
}

func TestResumeRejectsMissingWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	log, err := Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	log.Append("session_started", 0, map[string]any{"cwd": filepath.Join(dir, "missing")})
	path := log.Path
	log.Close()
	if _, _, err := Resume(path); err == nil {
		t.Fatal("missing cwd accepted")
	}
}

func TestListSessionsOrdersByActivityAndTruncatesMessage(t *testing.T) {
	dir := t.TempDir()
	for _, message := range []string{string(make([]byte, 90)), "new"} {
		log, err := Create(dir)
		if err != nil {
			t.Fatal(err)
		}
		log.Append("session_started", 0, map[string]any{"cwd": t.TempDir(), "model": "test"})
		log.Append("user_message", 1, map[string]any{"text": message})
		log.Close()
	}
	sessions, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 || len(sessions[0].FirstMessage) > 80 {
		t.Fatalf("%#v", sessions)
	}
	_, _ = os.Stat(dir)
}
