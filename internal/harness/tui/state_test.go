package tui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

func ev(agent, kind string, data any) session.Event {
	raw, _ := json.Marshal(data)
	return session.Event{Agent: agent, Type: kind, Data: raw}
}

func sampleEvents() []session.Event {
	return []session.Event{
		ev("main", "session_started", map[string]any{"role": "ceo"}),
		ev("main", "user_message", map[string]any{"text": "where is Total?"}),
		ev("main", "model_response", map[string]any{"items": []any{map[string]any{"type": "tool_call", "name": "delegate", "arguments": map[string]any{"role": "explorer", "task": "find"}}}, "usage": map[string]any{"input_tokens": 100, "output_tokens": 5}}),
		ev("a1", "subagent_started", map[string]any{"role": "explorer", "depth": 1}),
		ev("a1", "model_response", map[string]any{"items": []any{map[string]any{"type": "tool_call", "name": "search", "arguments": map[string]any{"query": "func Total"}}}, "usage": map[string]any{"input_tokens": 40, "output_tokens": 2}}),
		ev("a1", "tool_call_finished", map[string]any{"status": "completed", "output": "1\n2\n3\n4\n5\n6\n7"}),
		ev("a1", "subagent_finished", map[string]any{"status": "completed"}),
		ev("main", "team_started", map[string]any{"run": "t1", "team": "review"}),
		ev("a2", "subagent_started", map[string]any{"role": "reviewer", "depth": 1, "call_id": "t1"}),
		ev("a2", "subagent_interrupted", map[string]any{}),
		ev("main", "team_interrupted", map[string]any{"run": "t1", "team": "review"}),
		ev("main", "model_response", map[string]any{"items": []any{map[string]any{"type": "message", "text": "In total.go"}}, "usage": map[string]any{"input_tokens": 150, "output_tokens": 9}}),
	}
}

// TestApplyBuildsConversationAgentsAndDetail (spec 043, T004).
func TestApplyBuildsConversationAgentsAndDetail(t *testing.T) {
	var s State
	for _, e := range sampleEvents() {
		s.Apply(e)
	}
	if len(s.Conversation) != 3 || s.Conversation[0] != (Entry{"you", "where is Total?"}) || s.Conversation[1] != (Entry{"", "Team review started. Tab shows its agents."}) || s.Conversation[2] != (Entry{"ceo", "In total.go"}) {
		t.Fatalf("conversation %+v", s.Conversation)
	}
	var rows []string
	for _, a := range s.Agents {
		rows = append(rows, a.ID+":"+a.Label()+":"+a.Team+":"+a.State)
	}
	if got := strings.Join(rows, " "); got != "main:ceo::running a1:explorer::done t1:team review:review:interrupted a2:reviewer:review:interrupted" {
		t.Fatalf("agents %s", got)
	}
	if s.Tokens != 306 || s.Agent("main").Tokens != 264 || s.Agent("a1").Tokens != 42 || s.Agent("t1").Depth != 1 || s.Agent("a2").Depth != 2 {
		t.Fatalf("tokens %d main %d a1 %d", s.Tokens, s.Agent("main").Tokens, s.Agent("a1").Tokens)
	}
	detail := strings.Join(s.Agent("a1").Detail, "\n")
	if detail != "→ search func Total\n  completed: 1\n2\n3\n4\n5\n… 2 more lines in the log" {
		t.Fatalf("detail %q", detail)
	}
	if s.Agent("main").Detail[0] != "→ delegate explorer" {
		t.Fatalf("main detail %q", s.Agent("main").Detail)
	}
}

// TestActivitySaysWhoWorks: the person sees whether to wait or to type (tui-design review).
func TestActivitySaysWhoWorks(t *testing.T) {
	var s State
	steps := []struct {
		event session.Event
		want  string
	}{
		{ev("main", "session_started", map[string]any{"role": "ceo"}), "ceo working"},
		{ev("main", "turn_finished", map[string]any{"outcome": "completed"}), ""},
		{ev("main", "team_started", map[string]any{"run": "p-1", "team": "implement-review"}), ""},
		{ev("a1", "subagent_started", map[string]any{"role": "assistant", "depth": 1, "call_id": "p-1"}), "team implement-review working · assistant"},
		{ev("a1", "subagent_finished", map[string]any{"status": "completed"}), ""},
		{ev("main", "user_message", map[string]any{"text": "ok"}), "ceo working"},
	}
	for i, step := range steps {
		s.Apply(step.event)
		if got := s.Activity(); got != step.want {
			t.Fatalf("step %d: %q, want %q", i, got, step.want)
		}
	}
}

// TestStreamingIsReplacedByTheLoggedAnswer: the stream shows while it arrives; the logged answer takes its place.
func TestStreamingIsReplacedByTheLoggedAnswer(t *testing.T) {
	var s State
	s.Apply(ev("main", "session_started", map[string]any{"role": "assistant"}))
	s.Text("Hel")
	s.Text("lo")
	if s.Streaming != "Hello" {
		t.Fatal(s.Streaming)
	}
	s.Apply(ev("", "model_response", map[string]any{"items": []any{map[string]any{"type": "message", "text": "Hello"}}}))
	if s.Streaming != "" || len(s.Conversation) != 1 || s.Conversation[0].Who != "assistant" {
		t.Fatalf("%+v %q", s.Conversation, s.Streaming)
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
		{"propose", map[string]any{"mode": 1, "question": "q"}, "q"},
		{"other", map[string]any{}, ""},
	} {
		if got := MainArgument(c.tool, c.input); got != c.want {
			t.Errorf("%s: %q", c.tool, got)
		}
	}
}
