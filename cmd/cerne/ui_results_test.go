package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/localization"
)

func TestResultsUseTheSharedLookOnlyInTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, language := range []localization.Language{localization.English, localization.PortugueseBrazil} {
		messages := localizer{language: language}
		text := messages.text("skill.installed", "cerne-context") + messages.text("skill.result", "codex", "1.0.0", "/tmp/a: b") + messages.text("runtime.list.agents") + "  reviewer  x: y\n"
		for _, test := range []struct {
			terminal bool
			args     []string
			styled   bool
		}{
			{true, []string{"skill", "install", "codex"}, true},
			{true, []string{"skill", "--help"}, false},
			{true, []string{"git", "inspect", "--json"}, false},
			{true, []string{"pipeline", "show", "fix"}, false},
			{false, []string{"skill", "install", "codex"}, false},
		} {
			file := withTerminal(t, test.terminal)
			if n, err := fmt.Fprint(presentResults(file, test.args, messages), text); err != nil || n != len(text) {
				t.Fatal(n, err)
			}
			data, _ := os.ReadFile(file.Name())
			if !test.styled {
				if string(data) != text {
					t.Fatalf("%v: %q", test, data)
				}
				continue
			}
			lines := strings.Split(string(data), "\n")
			if !strings.HasPrefix(lines[0], "✓ ") || !strings.HasSuffix(lines[3], "  /tmp/a: b") || lines[4] != "" || strings.HasSuffix(lines[5], ":") || lines[6] != "  reviewer  x: y" {
				t.Fatalf("%q", lines)
			}
			if strings.Index(lines[1], "codex") != strings.Index(lines[2], "1.0.0") && language == localization.English {
				t.Fatalf("values not aligned: %q", lines)
			}
		}
	}
}

func TestBuiltinDescriptionsAreTranslated(t *testing.T) {
	definitions, err := delegation.Load("", "", false)
	if err != nil {
		t.Fatal(err)
	}
	english, portuguese := localizer{language: localization.English}, localizer{language: localization.PortugueseBrazil}
	for _, id := range definitions.PipelineIDs() {
		pipeline, err := definitions.Pipeline(id)
		if err != nil {
			t.Fatal(err)
		}
		if pipelineDescription(english, pipeline) != pipeline.Description || pipelineDescription(portuguese, pipeline) == pipeline.Description {
			t.Errorf("flow %s", id)
		}
		pipeline.Origin, pipeline.Description = delegation.OriginGlobal, "own"
		if pipelineDescription(portuguese, pipeline) != "own" {
			t.Errorf("an own flow named %s must keep its text", id)
		}
	}
	for _, id := range definitions.AgentIDs() {
		agent, err := definitions.Agent(id)
		if err != nil {
			t.Fatal(err)
		}
		if roleDescription(english, agent) != agent.Description || roleDescription(portuguese, agent) == agent.Description {
			t.Errorf("role %s", id)
		}
	}
}
