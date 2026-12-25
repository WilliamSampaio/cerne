package main

import (
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

func TestAgentNextTurnCountsUserMessages(t *testing.T) {
	log, err := session.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if turn := agentNextTurn(log.Path); turn != 1 {
		t.Fatalf("new session turn = %d", turn)
	}
	for turn := 1; turn <= 2; turn++ {
		if err := log.Append("user_message", turn, map[string]string{"text": "hi"}); err != nil {
			t.Fatal(err)
		}
		if err := log.Append("turn_finished", turn, map[string]string{"outcome": "completed"}); err != nil {
			t.Fatal(err)
		}
	}
	if turn := agentNextTurn(log.Path); turn != 3 {
		t.Fatalf("third turn = %d", turn)
	}
}
