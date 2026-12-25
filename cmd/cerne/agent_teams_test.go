package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeAgentTeam(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAgentTeamsListsBuiltinProjectAndInvalid(t *testing.T) {
	home, project := promptTestSetup(t, nil), t.TempDir()
	useAgentCWD(t, project)
	dir := filepath.Join(project, ".cerne", "teams")
	writeAgentTeam(t, dir, "answer", "description: Answers with evidence.\ncapabilities: [research]\ncoordination: single\nroles: [explorer]\n")
	writeAgentTeam(t, dir, "broken", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [nao-existe]\n")
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"teams"}, &stdout, &stderr, localizer{}, home); code != 0 || !strings.Contains(stdout.String(), "implement-review") || !strings.Contains(stdout.String(), "answer") || !strings.Contains(stderr.String(), "team-role-unknown") {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	if code := runAgent([]string{"teams", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatal(code)
	}
	var listed struct {
		SchemaVersion int `json:"schema_version"`
		Teams         []struct {
			Name, Origin, Coordination string
			Path                       *string
			Capabilities, Roles        []string
		}
		Invalid []struct{ Code string }
	}
	if err := json.Unmarshal(stdout.Bytes(), &listed); err != nil || listed.SchemaVersion != 1 || len(listed.Invalid) != 1 || listed.Invalid[0].Code != "team-role-unknown" {
		t.Fatalf("%s %v", stdout.String(), err)
	}
	for _, team := range listed.Teams {
		if team.Name == "implement-review" && (team.Origin != "builtin" || team.Path != nil || strings.Join(team.Roles, ",") != "assistant,reviewer") {
			t.Fatalf("builtin=%+v", team)
		}
	}
}
