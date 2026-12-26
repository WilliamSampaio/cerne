package ceo

import (
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

func catalog(t *testing.T) Catalog {
	t.Helper()
	set := teams.Load(t.TempDir(), t.TempDir(), func(string) bool { return true })
	return Catalog{Teams: set, Flows: flows.Load(t.TempDir(), t.TempDir()), Budget: 1000}
}

func TestValidateProposals(t *testing.T) {
	c := catalog(t)
	composed := `name: two
version: 1.0.0
description: d
when_to_use: w
steps:
  look:
    requires: research
    deliverable: facts
  do:
    requires: implementation
    depends_on: [look]
    deliverable: done`
	quote := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "\n", `\n`), `"`, `\"`) }
	base := `"goal":"g","criteria":["c"],"reason":"r"`
	for input, want := range map[string]string{
		`{"mode":"team","team":"explore",` + base + `}`:                                                                                                         "",
		`{"mode":"flow","flow":{"name":"generic"},` + base + `}`:                                                                                                "",
		`{"mode":"flow","flow":{"definition":"` + quote(composed) + `"},` + base + `}`:                                                                          "",
		`{"mode":"team","team":"nope",` + base + `}`:                                                                                                            "no team named",
		`{"mode":"team","team":"explore","flow":{"name":"generic"},` + base + `}`:                                                                               "takes team",
		`{"mode":"flow","flow":{"name":"nope"},` + base + `}`:                                                                                                   "no flow named",
		`{"mode":"flow","flow":{},` + base + `}`:                                                                                                                "name or definition",
		`{"mode":"flow","flow":{"definition":"name: x"},` + base + `}`:                                                                                          "composed flow",
		`{"mode":"flow","flow":{"definition":"` + quote(strings.Replace(composed, "research", "council", 1)) + `"},` + base + `}`:                               "flow-capability-reserved",
		`{"mode":"flow","flow":{"definition":"` + quote(strings.Replace(composed, "name: two", "name: generic", 1)) + `"},` + base + `}`:                        "taken by a catalog flow",
		`{"mode":"flow","flow":{"definition":"` + quote(strings.Replace(composed, "requires: implementation", "requires: translation", 1)) + `"},` + base + `}`: "no team declares translation",
		`{"mode":"flow","flow":{"name":"generic"},"budget":5000,` + base + `}`:                                                                                  "above the session",
		`{"mode":"team","team":"explore","goal":"g","criteria":[],"reason":"r"}`:                                                                                "criteria",
		`{"mode":"team","team":"explore","criteria":["c"],"reason":"r"}`:                                                                                        "goal",
		`{"mode":"answer",` + base + `}`:                                                                                                                        "mode must be",
		`{"mode":"team","team":"explore","extra":1,` + base + `}`:                                                                                               "unknown field",
		`{"mode":"flow","flow":{"name":"generic"},"bindings":{"research":"review"},` + base + `}`:                                                               "does not declare",
	} {
		p, flow, err := Validate([]byte(input), c)
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", input, err)
			}
			if p.Mode == "flow" && len(flow.Steps) == 0 {
				t.Errorf("%s: no flow", input)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want %q, got %v", input, want, err)
		}
	}
	bad := []byte(`{"mode":"flow","flow":{"definition":"name: x"},` + base + `}`)
	_, _, cause := Validate(bad, c)
	if !Composed(bad) || Composed([]byte(`{"mode":"flow","flow":{"name":"generic"},`+base+`}`)) {
		t.Fatal("Composed")
	}
	if p, flow, err := Validate(FallBack(bad, cause), c); err != nil || flow.Name != "generic" || !strings.Contains(p.Reason, "Fell back to the generic flow") {
		t.Fatalf("fallback: %v %s %q", err, flow.Name, p.Reason)
	}
	if summary := Summary(c); !strings.Contains(summary, "generic 1.0.0") || !strings.Contains(summary, "implement-review: implementation") {
		t.Fatal(summary)
	}
}
