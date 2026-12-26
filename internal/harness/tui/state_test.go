package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

func ev(agent, kind string, data any) session.Event {
	raw, _ := json.Marshal(data)
	return session.Event{Agent: agent, Type: kind, Data: raw}
}

func at(e session.Event, second int) session.Event {
	e.Time = fmt.Sprintf("2026-12-26T10:00:%02dZ", second)
	return e
}

func toolCall(id, name string, args map[string]any) map[string]any {
	return map[string]any{"type": "tool_call", "call_id": id, "name": name, "arguments": args}
}

func sampleEvents() []session.Event {
	return []session.Event{
		at(ev("main", "session_started", map[string]any{"role": "ceo", "model": "gpt-6-luna", "cwd": "/w"}), 0),
		at(ev("main", "user_message", map[string]any{"text": "where is Total?"}), 1),
		at(ev("main", "model_response", map[string]any{"items": []any{toolCall("c1", "read_file", map[string]any{"path": "total.go"})}, "usage": map[string]any{"input_tokens": 100, "output_tokens": 5, "cache_read_input_tokens": 40}}), 2),
		at(ev("main", "tool_call_finished", map[string]any{"call_id": "c1", "status": "succeeded", "output": "a\nb\nc"}), 3),
		at(ev("main", "team_started", map[string]any{"run": "t1", "team": "review"}), 4),
		at(ev("a1", "subagent_started", map[string]any{"role": "reviewer", "depth": 1, "call_id": "t1"}), 4),
		at(ev("a1", "model_response", map[string]any{"items": []any{toolCall("c2", "search", map[string]any{"query": "func Total"})}, "usage": map[string]any{"input_tokens": 40, "output_tokens": 2}}), 5),
		at(ev("a1", "tool_call_finished", map[string]any{"call_id": "c2", "status": "succeeded", "output": `[{"Path":"a"}]`}), 6),
		at(ev("a1", "subagent_finished", map[string]any{"status": "completed"}), 34),
		at(ev("main", "team_delivered", map[string]any{"run": "t1", "team": "review", "delivery": map[string]any{"status": "completed"}}), 35),
		at(ev("main", "model_response", map[string]any{"items": []any{map[string]any{"type": "message", "text": "In total.go"}}, "usage": map[string]any{"input_tokens": 150, "output_tokens": 9}}), 37),
		at(ev("main", "turn_finished", map[string]any{"outcome": "completed"}), 37),
	}
}

// TestApplyPrintsFinishedLines (spec 043 revision 2, T022): each event gives the lines of contracts/screen.md.
func TestApplyPrintsFinishedLines(t *testing.T) {
	var s State
	var got []string
	for _, e := range sampleEvents() {
		for _, line := range s.Apply(e) {
			got = append(got, fmt.Sprintf("%s|%d|%s", line.Kind, line.Depth, line.Text))
		}
	}
	want := []string{
		"you|0|where is Total?",
		"tool|0|read_file(total.go)",
		"result|0|3 lines",
		"team|0|team review started",
		"ok|2|reviewer · 1 calls · 42 tokens · 30s",
		"ok|0|team review: completed",
		"agent|0|In total.go",
		"meta|0|ceo · gpt-6-luna · 2.0s · 159 tokens",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if s.Tokens != 306 || s.CacheRead != 40 || s.Input != 290 || s.LastAnswer() != "In total.go" || s.CWD != "/w" || s.Activity() != "" {
		t.Fatalf("tokens %d cache %d/%d last %q activity %q", s.Tokens, s.CacheRead, s.Input, s.LastAnswer(), s.Activity())
	}
}

// TestActivitySaysWhoWorks: the person sees whether to wait or to type.
func TestActivitySaysWhoWorks(t *testing.T) {
	var s State
	steps := []struct {
		event session.Event
		want  string
	}{
		{ev("main", "session_started", map[string]any{"role": "ceo"}), ""},
		{ev("main", "user_message", map[string]any{"text": "go"}), "ceo working"},
		{ev("main", "turn_finished", map[string]any{"outcome": "completed"}), ""},
		{ev("main", "team_started", map[string]any{"run": "p-1", "team": "implement-review"}), ""},
		{ev("a1", "subagent_started", map[string]any{"role": "assistant", "depth": 1, "call_id": "p-1"}), "team implement-review working · assistant"},
		{ev("a1", "model_response", map[string]any{"items": []any{toolCall("x", "shell", map[string]any{"command": "go test"})}}), "team implement-review working · assistant"},
		{ev("a1", "subagent_finished", map[string]any{"status": "completed"}), ""},
	}
	for i, step := range steps {
		s.Apply(step.event)
		if got := s.Activity(); got != step.want {
			t.Fatalf("step %d: %q, want %q", i, got, step.want)
		}
		if i == 5 && (len(s.Running()) != 1 || s.Running()[0].Recent[0] != "shell(go test)") {
			t.Fatalf("running %+v", s.Running())
		}
	}
}

func TestSummary(t *testing.T) {
	for _, c := range []struct{ tool, status, output, want string }{
		{"read_file", "succeeded", "a\nb", "2 lines"},
		{"search", "succeeded", "null", "0 matches"},
		{"list_files", "succeeded", `["a","b"]`, "2 files"},
		{"list_files", "succeeded", `["a"]`, "1 file"},
		{"shell", "succeeded", "=== RUN\nok  pkg 1.2s\n", "ok  pkg 1.2s"},
		{"edit_file", "succeeded", "edited a.go", "edited a.go"},
		{"shell", "failed", "exit 1\nmore", "failed: exit 1 …"},
		{"web_fetch", "refused", "refused", "refused: refused"},
	} {
		if got := Summary(c.tool, c.status, c.output); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.tool, c.status, got, c.want)
		}
	}
}

func TestMainArgument(t *testing.T) {
	for _, c := range []struct {
		tool  string
		input map[string]any
		want  string
	}{
		{"read_file", map[string]any{"path": "a.go", "offset": 3}, "a.go"},
		{"shell", map[string]any{"command": "go test"}, "go test"},
		{"delegate", map[string]any{"role": "", "team": "review"}, "review"},
		{"propose", map[string]any{"mode": "team", "team": "review", "goal": "g"}, "review"},
		{"ask", map[string]any{"mode": 1, "question": "q"}, "q"},
		{"other", map[string]any{}, ""},
	} {
		if got := MainArgument(c.tool, c.input); got != c.want {
			t.Errorf("%s: %q", c.tool, got)
		}
	}
}
