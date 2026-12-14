package main

import (
	"strings"
	"testing"
)

func TestCLIPipelineShowsFlowsRolesAndExecutors(t *testing.T) {
	fixture := newDelegationFixture(t)
	list := fixture.mustRun(t, "pipeline", "list")
	for _, expected := range []string{"question", "fix", "improvement", "idea", "analyst", "advisor", "[inicial]"} {
		if !strings.Contains(list, expected) {
			t.Errorf("lista sem %q", expected)
		}
	}
	if show := fixture.mustRun(t, "pipeline", "show", "question"); !strings.Contains(show, "este chat") || strings.Contains(show, "cerne delegate read --pipeline") {
		t.Errorf("sem ligação:\n%s", show)
	}
	fixture.mustRun(t, "runtime", "set", "analyst", "codex")
	show := fixture.mustRun(t, "pipeline", "show", "question")
	for _, expected := range []string{"Fluxo: question (inicial)", "1. analyze: analyst, só lê, codex (gpt-6-sol), global", "cerne delegate read --pipeline question --stage analyze --task", "Pode propor em seguida: fix, improvement, idea", "How to conduct"} {
		if !strings.Contains(show, expected) {
			t.Errorf("fluxo sem %q:\n%s", expected, show)
		}
	}
	if role := fixture.mustRun(t, "pipeline", "role", "analyst"); !strings.HasPrefix(role, "Papel: analyst (inicial)\n") || !strings.Contains(role, "evidence") {
		t.Errorf("papel:\n%s", role)
	}
	for _, args := range [][]string{{"show", "absent"}, {"role", "absent"}} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"pipeline"}, args...)...); status != 1 || stdout != "" || !strings.Contains(stderr, "not-found") {
			t.Errorf("%v: %d %q %q", args, status, stdout, stderr)
		}
	}
	for _, args := range [][]string{{}, {"show"}, {"list", "x"}, {"show", "--x"}, {"x", "y"}} {
		if status, stdout, stderr := fixture.run(t, fixture.root, nil, append([]string{"pipeline"}, args...)...); status != 2 || stdout != "" || stderr == "" {
			t.Errorf("%v: %d", args, status)
		}
	}
}
