package roles

import (
	"errors"
	"strings"
	"testing"
)

func TestParseAcceptsInlineAndBlockLists(t *testing.T) {
	for _, header := range []string{"skills: [code-review, \"go-test\"]", "skills:\n  - code-review\n  - go-test"} {
		role, err := Parse("reviewer", []byte("---\ndescription: Reviews a change.\naccess: run\nmodel: large\n"+header+"\n---\n\nCheck each criterion.\n"))
		if err != nil {
			t.Fatal(err)
		}
		if role.Access != "run" || role.Model != "large" || strings.Join(role.Skills, ",") != "code-review,go-test" || role.Instructions != "Check each criterion." {
			t.Fatalf("%+v", role)
		}
	}
}

func TestParseDefaults(t *testing.T) {
	role, err := Parse("x", []byte("---\ndescription: 'Quoted.'\n---\nBody"))
	if err != nil || role.Access != "read" || role.Model != "default" || role.Description != "Quoted." || role.Skills == nil {
		t.Fatalf("%+v %v", role, err)
	}
}

func TestParseWeb(t *testing.T) {
	role, err := Parse("x", []byte("---\ndescription: d\nweb: true\n---\nbody"))
	if err != nil || !role.Web {
		t.Fatalf("%+v %v", role, err)
	}
}

func TestParseRejectsEachInvalidCase(t *testing.T) {
	good := "---\ndescription: d\n---\nbody\n"
	cases := []struct{ name, text, code string }{
		{"Bad_Name", good, "role-name-invalid"},
		{strings.Repeat("a", 65), good, "role-name-invalid"},
		{"x", "description: d\nbody", "role-header-missing"},
		{"x", "---\ndescription: d\nbody", "role-header-missing"},
		{"x", "---\ndescription d\n---\nbody", "role-header-invalid"},
		{"x", "---\ndescription: d\ndescription: e\n---\nbody", "role-header-invalid"},
		{"x", "---\ndescription: d\n  access: run\n---\nbody", "role-header-invalid"},
		{"x", "---\ndescription: d\ncolor: red\n---\nbody", "role-key-unknown"},
		{"x", "---\ndescription: d\noutput: x\n---\nbody", "role-key-reserved"},
		{"x", "---\naccess: run\n---\nbody", "role-description-missing"},
		{"x", "---\ndescription: d\nweb: yes\n---\nbody", "role-web-invalid"},
		{"x", "---\ndescription: d\naccess: run\nweb: true\n---\nbody", "role-web-invalid"},
		{"x", "---\ndescription: " + strings.Repeat("d", 301) + "\n---\nbody", "role-header-invalid"},
		{"x", "---\ndescription: d\naccess: admin\n---\nbody", "role-access-invalid"},
		{"x", "---\ndescription: d\nmodel: huge\n---\nbody", "role-model-invalid"},
		{"x", "---\ndescription: d\nskills: code-review\n---\nbody", "role-skills-invalid"},
		{"x", "---\ndescription: d\nskills: [Bad Skill]\n---\nbody", "role-skills-invalid"},
		{"x", "---\ndescription: d\n---\n  \n", "role-body-empty"},
		{"x", good + strings.Repeat("x", 64<<10), "role-too-large"},
		{"x", "---\ndescription: \xff\n---\nbody", "role-header-invalid"},
	}
	for _, c := range cases {
		_, err := Parse(c.name, []byte(c.text))
		var roleErr *Error
		if !errors.As(err, &roleErr) || roleErr.Code != c.code {
			t.Errorf("%q %q: got %v, want %s", c.name, c.text[:min(len(c.text), 40)], err, c.code)
		}
	}
}
