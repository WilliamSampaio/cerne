package board

import (
	"encoding/json"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

func event(kind string, data any) session.Event {
	raw, _ := json.Marshal(data)
	return session.Event{Type: kind, Agent: "main", Data: raw}
}

// TestProjectAmendmentsDecisionsAndTokens: the CEO's events of spec 039 on the board of spec 038.
func TestProjectAmendmentsDecisionsAndTokens(t *testing.T) {
	usage := map[string]any{"usage": map[string]int{"input_tokens": 7, "output_tokens": 3}}
	b := Project([]session.Event{
		event("model_response", usage), // the CEO's proposal: before the flow, outside its budget
		event("flow_started", map[string]any{"definition": map[string]any{"name": "two", "steps": []map[string]any{{"id": "look"}}}, "goal": "g", "bindings": map[string]string{"x": "a"}, "limits": map[string]int{"budget": 100}}),
		event("model_response", usage),
		event("flow_amended", map[string]any{"definition": map[string]any{"name": "two", "steps": []map[string]any{{"id": "look"}, {"id": "docs"}}}, "budget": 200}),
		event("flow_paused", map[string]string{"reason": "failed_twice", "task_id": "look.2"}),
		event("flow_decision", map[string]string{"reason": "failed_twice", "choice": "retry", "source": "ceo", "task_id": "look.2", "decision_id": "dec-1"}),
	})
	if len(b.Flow.Steps) != 2 || b.Goal != "g" || b.Bindings["x"] != "a" || b.Limits.Budget != 200 {
		t.Fatalf("amendment: %+v", b)
	}
	if b.Pause != nil || len(b.Decisions) != 1 || b.Decisions[0].DecisionID != "dec-1" || b.Decisions[0].Source != "ceo" {
		t.Fatalf("decision: %+v", b.Decisions)
	}
	if b.Used != 10 {
		t.Fatalf("used %d, want only the tokens after flow_started", b.Used)
	}
}
