package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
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

func TestAgentTeamFlagErrors(t *testing.T) {
	home, project := promptTestSetup(t, nil), t.TempDir()
	useAgentCWD(t, project)
	writeAgentTeam(t, filepath.Join(project, ".cerne", "teams"), "broken", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [nao-existe]\n")
	many := []string{"--team", "solo", "--prompt", "x"}
	for range 21 {
		many = append(many, "--criteria", "c")
	}
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--team", "solo"}, 2, "--team needs --prompt"},
		{[]string{"--team", "solo", "--prompt", "x", "--role", "explorer"}, 2, "--team needs --prompt"},
		{[]string{"--prompt", "x", "--criteria", "c"}, 2, "need --team"},
		{many, 2, "up to 20"},
		{[]string{"--team", "nobody", "--prompt", "x", "--model", "m"}, 3, "agent-team-not-found"},
		{[]string{"--team", "broken", "--prompt", "x", "--model", "m"}, 2, "team-role-unknown"},
	} {
		var stdout, stderr bytes.Buffer
		if code := runAgent(c.args, &stdout, &stderr, localizer{}, home); code != c.code || !strings.Contains(stderr.String(), c.want) {
			t.Errorf("%v: code=%d stderr=%s", c.args, code, stderr.String())
		}
	}
}

func TestAgentTeamRunsAndReportsTheDelivery(t *testing.T) {
	deliver := func(status string) fake.Step {
		return fake.Step{Check: func(request conn.Request) error {
			if !strings.Contains(request.Items[0].Text, "Goal: count lines\nAcceptance criteria:\n1. exact number\nInputs:\n- file a.txt") {
				t.Errorf("task block=%q", request.Items[0].Text)
			}
			return nil
		}, Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "v", Name: "deliver", Arguments: json.RawMessage(`{"status":"` + status + `","summary":"3 lines","artifacts":[],"evidence":["wc -l says 3"],"open_items":[]}`)}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 9}}}}
	}
	for _, c := range []struct {
		status string
		code   int
	}{{"completed", 0}, {"blocked", 0}, {"failed", 1}} {
		home, project := promptTestSetup(t, []fake.Step{deliver(c.status)}), t.TempDir()
		useAgentCWD(t, project)
		writeAgentTeam(t, filepath.Join(project, ".cerne", "teams"), "solo", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [explorer]\n")
		var stdout, stderr bytes.Buffer
		if code := runAgent([]string{"--team", "solo", "--prompt", "count lines", "--criteria", "exact number", "--input", "file a.txt", "--model", "m", "--json"}, &stdout, &stderr, localizer{}, home); code != c.code {
			t.Fatalf("%s: code=%d stderr=%s", c.status, code, stderr.String())
		}
		var result struct {
			Status, Team string
			Delivery     struct{ Status string }
			Attempts     int
			Usage        conn.Usage
		}
		if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || result.Status != c.status || result.Team != "solo" || result.Delivery.Status != c.status || result.Attempts != 1 || result.Usage.InputTokens != 9 {
			t.Fatalf("%s %v", stdout.String(), err)
		}
	}
}

func TestAgentTeamResumeShowsTheDeliveryOrAnInterruption(t *testing.T) {
	home := promptTestSetup(t, nil)
	cwd := t.TempDir()
	log, err := session.Create(filepath.Join(home, ".cerne", "agent", "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	log.Append("session_started", 0, map[string]any{"cwd": cwd, "team": "solo"})
	log.Append("team_started", 0, map[string]any{"run": "main", "team": "solo", "task": map[string]any{"goal": "g"}})
	id := log.ID
	log.Close()
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--resume", id, "--json"}, &stdout, &stderr, localizer{}, home); code != 1 || !strings.Contains(stdout.String(), `"status":"failed"`) {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	// The second resume finds the interruption already recorded and shows the same result.
	if code := runAgent([]string{"--resume", id}, &stdout, &stderr, localizer{}, home); code != 1 || !strings.Contains(stdout.String(), "interrupted before it delivered") {
		t.Fatalf("code=%d stdout=%s", code, stdout.String())
	}
}
