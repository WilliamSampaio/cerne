package teams

import (
	"errors"
	"strings"
	"testing"
)

func exists(name string) bool { return name == "assistant" || name == "explorer" || name == "reviewer" }

func TestParseAcceptsEachMode(t *testing.T) {
	for name, text := range map[string]string{
		"lead":   "description: Leads.\ncapabilities: [planning]\ncoordination: leader\nleader: assistant\nroles: [explorer, reviewer]\nskills: [code-review]\n",
		"script": "description: Steps.\ncapabilities: [implementation]\ncoordination: script\nsteps:\n  - role: assistant\n    instruction: Do it.\n",
		"single": "description: One.\ncapabilities: [research, custom-thing]\ncoordination: single\nroles: [explorer]\n",
	} {
		team, err := Parse(name, []byte(text), exists)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(team.Members()) == 0 {
			t.Fatalf("%s: no members", name)
		}
	}
}

func TestParseRejectsEachInvalidCase(t *testing.T) {
	cases := []struct{ name, text, code string }{
		{"Bad", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [explorer]\n", "team-name-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [explorer]\n" + strings.Repeat("#", 64<<10), "team-too-large"},
		{"x", "description: [unclosed\n", "team-yaml-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [explorer]\ncolor: red\n", "team-key-unknown"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: script\nsteps:\n  - role: assistant\n    instruction: i\n    extra: 1\n", "team-key-unknown"},
		{"x", "capabilities: [x]\ncoordination: single\nroles: [explorer]\n", "team-description-missing"},
		{"x", "description: d\ncoordination: single\nroles: [explorer]\n", "team-capabilities-invalid"},
		{"x", "description: d\ncapabilities: [Bad Name]\ncoordination: single\nroles: [explorer]\n", "team-capabilities-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: mob\n", "team-coordination-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: leader\nroles: [explorer]\n", "team-leader-missing"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: leader\nleader: assistant\n", "team-roles-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [explorer, reviewer]\n", "team-roles-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: script\nroles: [explorer]\nsteps:\n  - role: assistant\n    instruction: i\n", "team-roles-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [explorer]\nsteps:\n  - role: assistant\n    instruction: i\n", "team-steps-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: script\n", "team-steps-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: script\nsteps:\n  - role: assistant\n    instruction: " + strings.Repeat("i", 2001) + "\n", "team-steps-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: script\nleader: assistant\nsteps:\n  - role: assistant\n    instruction: i\n", "team-key-unknown"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [nobody]\n", "team-role-unknown"},
		{"x", "description: d\ncapabilities: x\ncoordination: single\nroles: [explorer]\n", "team-yaml-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: panel\nroles: [explorer]\n", "team-panel-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: panel\nroles: [a, b, c, d, e, f]\n", "team-panel-invalid"},
		{"x", "description: d\ncapabilities: [x]\ncoordination: panel\nleader: explorer\nroles: [explorer, reviewer]\n", "team-panel-invalid"},
	}
	for _, c := range cases {
		_, err := Parse(c.name, []byte(c.text), exists)
		var teamErr *Error
		if !errors.As(err, &teamErr) || teamErr.Code != c.code {
			t.Errorf("%s %q: got %v, want %s", c.name, c.text[:min(40, len(c.text))], err, c.code)
		}
	}
}
