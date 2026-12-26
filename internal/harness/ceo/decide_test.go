package ceo

import (
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
)

func TestAllowedOncePerStepAndOnlyRetryOrAnswer(t *testing.T) {
	b := board.Board{Tasks: []board.Task{{ID: "build.1", Step: "build"}, {ID: "build.2", Step: "build"}, {ID: "build.3", Step: "build"}, {ID: "check.1", Step: "check"}}}
	b.Pause = &board.Pause{Reason: "failed_twice", TaskID: "build.2"}
	if !Allowed(b, "failed_twice", "retry", "build.2") || !MayDecide(b) {
		t.Fatal("first retry of a step refused")
	}
	for _, c := range []struct{ reason, choice, task string }{
		{"failed_twice", "skip", "build.2"},  // only retry
		{"failed_twice", "retry", "check.1"}, // not the paused task
		{"blocked", "answer", "build.2"},     // not what the flow waits on
	} {
		if Allowed(b, c.reason, c.choice, c.task) {
			t.Errorf("%+v allowed", c)
		}
	}
	b.Decisions = []board.Decision{{Reason: "failed_twice", Choice: "retry", Source: "ceo", TaskID: "build.2"}}
	b.Pause = &board.Pause{Reason: "failed_twice", TaskID: "build.3"}
	if Allowed(b, "failed_twice", "retry", "build.3") || MayDecide(b) {
		t.Fatal("second CEO retry of the same step allowed; it goes to the person")
	}
	b.Pause = &board.Pause{Reason: "blocked", TaskID: "build.3"}
	if !Allowed(b, "blocked", "answer", "build.3") {
		t.Fatal("an answer is counted apart from a retry")
	}
	for _, reason := range []string{"returns_limit", "budget", "approval", "interrupted_write"} {
		b.Pause = &board.Pause{Reason: reason, TaskID: "check.1"}
		if MayDecide(b) {
			t.Errorf("%s goes to the person", reason)
		}
	}
}
