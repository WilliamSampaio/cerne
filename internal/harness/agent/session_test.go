package agent

import (
	"fmt"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

func TestSessionTurnsKeepHistoryAndNumbering(t *testing.T) {
	log, err := session.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if err := log.Append("session_started", 0, map[string]any{"model": "test", "instructions": "from log"}); err != nil {
		t.Fatal(err)
	}
	model := fake.New(nil, []fake.Step{
		{Events: []conn.Event{{Type: conn.TextDelta, Text: "one"}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: func(request conn.Request) error {
			if request.Instructions != "from log" || len(request.Items) != 3 || request.Items[0].Text != "first" || request.Items[1].Text != "one" {
				t.Errorf("request=%#v", request)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	s := &Session{Loop: Loop{Connection: model, Model: "test", MaxSteps: 3}, Log: log}
	for _, prompt := range []string{"first", "second"} {
		if _, outcome, err := s.Turn(t.Context(), prompt); err != nil || outcome != "completed" {
			t.Fatalf("%s: %s %v", prompt, outcome, err)
		}
	}
	events, _, _ := session.Read(log.Path)
	var turns []int
	for _, event := range events {
		if event.Type == "turn_finished" {
			turns = append(turns, event.Turn)
		}
	}
	if fmt.Sprint(turns) != "[1 2]" {
		t.Fatalf("turn_finished turns = %v", turns)
	}
}

func TestErrorCodeRecognisesWrappedSentinels(t *testing.T) {
	if code := ErrorCode(fmt.Errorf("%w: %w", ErrSessionWrite, fmt.Errorf("disk full"))); code != "agent-session-write-failed" {
		t.Fatal(code)
	}
	if code := ErrorCode(ErrStreamInterrupted); code != "agent-stream-interrupted" {
		t.Fatal(code)
	}
}
