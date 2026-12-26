package session

import (
	"fmt"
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

func TestListNamesFlowAndTeamSessionsByTheirGoal(t *testing.T) {
	dir := t.TempDir()
	for _, started := range []struct {
		kind string
		data map[string]any
	}{{"flow_started", map[string]any{"goal": "make a\npage"}}, {"team_started", map[string]any{"run": "main", "task": map[string]any{"goal": "fix it"}}}} {
		log, err := Create(dir)
		if err != nil {
			t.Fatal(err)
		}
		log.Append("session_started", 0, map[string]any{"cwd": dir})
		log.Append(started.kind, 0, started.data)
		log.As("a1").Append("user_message", 1, map[string]any{"text": "Task from the caller. Do not change it."})
		log.Close()
	}
	sessions, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string]bool{}
	for _, s := range sessions {
		titles[s.FirstMessage] = true
	}
	if !titles["make a page"] || !titles["fix it"] {
		t.Fatalf("titles=%v", titles)
	}
}

func TestResumeMarksUnfinishedSubagentsAndTheirDelegateCalls(t *testing.T) {
	log, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a1, a2 := log.As("a1"), log.As("a2")
	for _, step := range []struct {
		log  *Log
		kind string
		data any
	}{
		{log, "session_started", map[string]any{"cwd": t.TempDir(), "model": "m", "instructions": "main"}},
		{log, "user_message", map[string]any{"text": "go"}},
		{log, "model_response", map[string]any{"status": "completed", "items": []any{
			map[string]any{"type": "tool_call", "call_id": "d1", "name": "delegate", "arguments": map[string]any{}},
			map[string]any{"type": "tool_call", "call_id": "d2", "name": "delegate", "arguments": map[string]any{}}}}},
		{log, "tool_call_started", map[string]any{"call_id": "d1", "name": "delegate"}},
		{log, "tool_call_started", map[string]any{"call_id": "d2", "name": "delegate"}},
		{a1, "subagent_started", map[string]any{"parent": "main", "call_id": "d1", "instructions": "explore", "task": "find"}},
		{a2, "subagent_started", map[string]any{"parent": "main", "call_id": "d2", "instructions": "explore", "task": "other"}},
		{a1, "user_message", map[string]any{"text": "find"}},
		{a2, "user_message", map[string]any{"text": "other"}},
		{a2, "subagent_finished", map[string]any{"status": "completed", "final_text": "x"}},
		{log, "tool_call_finished", map[string]any{"call_id": "d2", "status": "succeeded", "output": "x"}},
		{a1, "model_response", map[string]any{"status": "completed", "items": []any{map[string]any{"type": "tool_call", "call_id": "s1", "name": "shell", "arguments": map[string]any{}}}}},
		{a1, "tool_call_started", map[string]any{"call_id": "s1", "name": "shell"}},
	} {
		if err := step.log.Append(step.kind, 1, step.data); err != nil {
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
	if projection.Subagents != 2 {
		t.Fatalf("subagents=%d", projection.Subagents)
	}
	events, _, _ := Read(path)
	got := map[string]string{}
	for _, event := range events {
		switch event.Type {
		case "subagent_interrupted":
			got[event.Agent+" subagent"] = "interrupted"
		case "tool_call_interrupted":
			got[event.Agent+" "+string(event.Data)] = "interrupted"
		}
	}
	want := map[string]string{"a1 subagent": "interrupted", `a1 {"call_id":"s1"}`: "interrupted", `main {"call_id":"d1"}`: "interrupted"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v", got)
	}
	main := projection.Items
	if last := main[len(main)-1]; last.CallID != "d1" || last.Output != "interrupted" {
		t.Fatalf("main last=%+v", last)
	}
	child := ProjectAgent(events, "a1")
	if child.Instructions != "explore" || child.Items[0].Text != "find" || child.Items[len(child.Items)-1].Output != "interrupted" {
		t.Fatalf("a1=%+v", child)
	}
}

func TestResumeMarksOnlyTheTeamRunsWithoutADelivery(t *testing.T) {
	log, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log.Append("session_started", 0, map[string]any{"cwd": t.TempDir()})
	log.As("a1").Append("team_started", 0, map[string]any{"run": "t1", "team": "done"})
	log.As("a1").Append("team_delivered", 0, map[string]any{"run": "t1"})
	log.As("a2").Append("team_started", 0, map[string]any{"run": "t2", "team": "cut"})
	path := log.Path
	log.Close()
	resumed, _, err := Resume(path)
	if err != nil {
		t.Fatal(err)
	}
	resumed.Close()
	events, _, _ := Read(path)
	var marked []string
	for _, event := range events {
		if event.Type == "team_interrupted" {
			marked = append(marked, event.Agent+" "+string(event.Data))
		}
	}
	if len(marked) != 1 || marked[0] != `a2 {"run":"t2","team":"cut"}` {
		t.Fatalf("team_interrupted=%v", marked)
	}
}
