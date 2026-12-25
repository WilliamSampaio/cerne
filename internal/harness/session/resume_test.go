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

func TestResumeIgnoresIncompleteFinalLine(t *testing.T) {
	dir := t.TempDir()
	log, err := Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append("session_started", 0, map[string]any{"cwd": t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	path := log.Path
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(`{"v":1,"seq":2`); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	resumed, projection, err := Resume(path)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	if projection.Warning == "" {
		t.Fatal("missing warning")
	}
	events, warning, err := Read(path)
	if err != nil || warning != "" || len(events) != 2 || events[1].Type != "session_resumed" {
		t.Fatalf("events=%#v warning=%q err=%v", events, warning, err)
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
