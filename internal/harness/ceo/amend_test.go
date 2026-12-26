package ceo

import (
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

func TestAmendChangesOnlyStepsNotStarted(t *testing.T) {
	flow := flows.Flow{Name: "two", Version: "1.0.0", Description: "d", WhenToUse: "w", Limits: flows.Limits{Returns: 3}, Steps: []flows.Step{
		{ID: "look", Requires: "x", Deliverable: "facts"},
		{ID: "check", Requires: "y", DependsOn: []string{"look"}, Deliverable: "a verdict"},
	}}
	b := board.Board{Flow: flow, Goal: "g", Bindings: map[string]string{"x": "looker", "y": "checker"}, Tasks: []board.Task{{ID: "look.1", Step: "look", State: "running"}}}
	set := teams.Set{Teams: []teams.Team{{Name: "writer", Capabilities: []string{"docs"}}}}
	a, err := Amend(b, []byte(`{"reason":"add docs","changes":[{"op":"add_step","step":{"id":"docs","requires":"docs","depends_on":["check"],"deliverable":"a README"}},{"op":"set_deliverable","id":"check","text":"a verdict with tests"},{"op":"set_budget","tokens":5000}]}`), set)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Flow.Steps) != 3 || a.Flow.Steps[1].Deliverable != "a verdict with tests" || a.Bindings["docs"] != "writer" || a.Budget != 5000 || a.Flow.Limits.Budget != 5000 {
		t.Fatalf("%+v", a)
	}
	if text := AmendText(a); !strings.Contains(text, "+ step docs (docs, team writer): a README") || !strings.Contains(text, "~ budget: 0 → 5000 tokens") {
		t.Fatal(text)
	}
	cases := map[string]string{
		`{"reason":"r","changes":[{"op":"remove_step","id":"look"}]}`:                                                               "already started",
		`{"reason":"r","changes":[{"op":"set_deliverable","id":"look","text":"t"}]}`:                                                "already started",
		`{"reason":"r","changes":[{"op":"remove_step","id":"nope"}]}`:                                                               "no step nope",
		`{"reason":"r","changes":[{"op":"add_step","step":{"id":"z","requires":"none","deliverable":"d"}}]}`:                        `no team declares "none"; requires takes one of docs`,
		`{"reason":"r","changes":[{"op":"add_step","step":{"id":"z","requires":"docs","depends_on":["ghost"],"deliverable":"d"}}]}`: "depends_on ghost is not a step; the steps are look",
		`{"reason":"r","changes":[{"op":"add_step","step":{"id":"z","requires":"council","deliverable":"d"}}]}`:                     "flow-capability-reserved",
		`{"reason":"r","changes":[{"op":"rename"}]}`:                                                                                "op \"rename\"",
	}
	for input, want := range cases {
		if _, err := Amend(b, []byte(input), set); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %s", input, err, want)
		}
	}
	if a, err := Amend(b, []byte(`{"reason":"r","changes":[{"op":"remove_step","id":"check"}]}`), set); err != nil || len(a.Flow.Steps) != 1 {
		t.Fatalf("remove a step not started: %v", err)
	}
}
