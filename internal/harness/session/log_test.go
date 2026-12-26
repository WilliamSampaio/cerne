package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestAppendAndReadEvents(t *testing.T) {
	log, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if !strings.Contains(log.ID, "-") {
		t.Fatal(log.ID)
	}
	for _, kind := range []string{"session_started", "approval", "tool_call_started", "turn_finished"} {
		if err := log.Append(kind, 1, map[string]any{"value": kind}); err != nil {
			t.Fatal(err)
		}
	}
	events, warning, err := Read(log.Path)
	if err != nil || warning != "" || len(events) != 4 {
		t.Fatal(len(events), warning, err)
	}
	for i, event := range events {
		if event.Seq != i+1 || event.V != 1 {
			t.Fatalf("event %d: %#v", i, event)
		}
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(log.Path)
		if info.Mode().Perm() != 0o600 {
			t.Fatal(info.Mode())
		}
		info, _ = os.Stat(filepath.Dir(log.Path))
		if info.Mode().Perm() != 0o700 {
			t.Fatal(info.Mode())
		}
	}
}

func TestReadIgnoresInvalidFinalLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	data := `{"v":1,"seq":1,"type":"user_message","data":{"text":"hi"}}` + "\n" + `{"v":1,"seq":2,`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	events, warning, err := Read(path)
	if err != nil || len(events) != 1 || warning == "" {
		t.Fatal(events, warning, err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != data {
		t.Fatal("file changed")
	}
}

func TestReadRejectsSequenceGapAndFutureVersion(t *testing.T) {
	for _, second := range []string{`{"v":1,"seq":3,"type":"user_message"}`, `{"v":2,"seq":2,"type":"user_message"}`} {
		path := filepath.Join(t.TempDir(), "events.jsonl")
		data := `{"v":1,"seq":1,"type":"user_message"}` + "\n" + second + "\n"
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		events, _, err := Read(path)
		if err == nil || len(events) != 1 {
			t.Fatalf("%s: %v %v", second, events, err)
		}
	}
}

func TestLogRecordsTheAgentOfEachEvent(t *testing.T) {
	log, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if err := log.Append("user_message", 1, map[string]string{"text": "hi"}); err != nil {
		t.Fatal(err)
	}
	if err := log.As("a1").Append("user_message", 1, map[string]string{"text": "task"}); err != nil {
		t.Fatal(err)
	}
	events, _, err := Read(log.Path)
	if err != nil || len(events) != 2 || events[0].Agent != "main" || events[1].Agent != "a1" {
		t.Fatalf("%+v %v", events, err)
	}
}

func TestLogAppendFromManyAgentsKeepsTheSequence(t *testing.T) {
	log, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	var wg sync.WaitGroup
	for agent := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			view := log.As(fmt.Sprintf("a%d", agent))
			for range 25 {
				if err := view.Append("model_response", 1, map[string]string{}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	events, warning, err := Read(log.Path)
	if err != nil || warning != "" || len(events) != 200 {
		t.Fatalf("events=%d warning=%q err=%v", len(events), warning, err)
	}
}

// TestObserveSeesEveryWrittenEventInFileOrder (spec 043): the screen hears each event of every agent as it is written.
func TestObserveSeesEveryWrittenEventInFileOrder(t *testing.T) {
	log, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	log.Observe(func(event Event) { seen = append(seen, fmt.Sprintf("%d:%s:%s", event.Seq, event.Agent, event.Type)) })
	if err := log.Append("user_message", 1, map[string]string{"text": "hi"}); err != nil {
		t.Fatal(err)
	}
	if err := log.As("a1").Append("subagent_started", 0, nil); err != nil {
		t.Fatal(err)
	}
	if err := log.Append("bad", 0, func() {}); err == nil {
		t.Fatal("a function cannot be logged")
	}
	log.Close()
	if err := log.Append("after", 0, nil); err == nil {
		t.Fatal("appended after Close")
	}
	if got := strings.Join(seen, " "); got != "1:main:user_message 2:a1:subagent_started" {
		t.Fatalf("seen %q", got)
	}
}

// TestProjectKeepsTheLastModelChange: a session resumed after /model keeps the model chosen last (spec 043).
func TestProjectKeepsTheLastModelChange(t *testing.T) {
	raw := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	events := []Event{
		{Type: "session_started", Data: raw(map[string]any{"model": "a"})},
		{Type: "model_changed", Data: raw(map[string]any{"model": "b"})},
	}
	if got := Project(events).Model; got != "b" {
		t.Fatalf("model %q", got)
	}
}
