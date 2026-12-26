package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
)

const twoStepFlow = "name: two\nversion: 1.0.0\ndescription: Looks, then checks.\nwhen_to_use: tests\nsteps:\n  look:\n    requires: x\n    deliverable: facts\n  check:\n    requires: y\n    depends_on: [look]\n    approval: user\n    deliverable: a verdict\n"

func flowProject(t *testing.T, flow string) string {
	t.Helper()
	project := t.TempDir()
	useAgentCWD(t, project)
	writeAgentTeam(t, filepath.Join(project, ".cerne", "flows"), "two", flow)
	dir := filepath.Join(project, ".cerne", "teams")
	writeAgentTeam(t, dir, "looker", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [explorer]\n")
	writeAgentTeam(t, dir, "checker", "description: d\ncapabilities: [y]\ncoordination: single\nroles: [reviewer]\n")
	return project
}

func deliverStep(summary string) fake.Step {
	return fake.Step{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "d", Name: "deliver", Arguments: json.RawMessage(`{"status":"completed","summary":"` + summary + `","artifacts":[],"evidence":["seen"],"open_items":[]}`)}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 10, OutputTokens: 2}}}}
}

func TestAgentFlowsListsAndBindSavesChoices(t *testing.T) {
	home := promptTestSetup(t, nil)
	project := flowProject(t, twoStepFlow)
	writeAgentTeam(t, filepath.Join(project, ".cerne", "flows"), "broken", "version: 1\n")
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"flows"}, &stdout, &stderr, localizer{}, home); code != 0 || !strings.Contains(stdout.String(), "generic") || !strings.Contains(stdout.String(), "two") || !strings.Contains(stderr.String(), "invalid flow") {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	var listed struct {
		Flows []struct {
			Name, Origin        string
			Steps, Capabilities []string
		}
		Invalid []struct{ Code string }
	}
	if code := runAgent([]string{"flows", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 || json.Unmarshal(stdout.Bytes(), &listed) != nil || len(listed.Invalid) != 1 {
		t.Fatalf("code=%d %s", code, stdout.String())
	}
	for _, flow := range listed.Flows {
		if flow.Name == "two" && (flow.Origin != "project" || strings.Join(flow.Steps, ",") != "look,check" || strings.Join(flow.Capabilities, ",") != "x,y") {
			t.Fatalf("two=%+v", flow)
		}
	}
	for _, c := range []struct {
		args []string
		code int
	}{{[]string{"bind", "x", "looker"}, 0}, {[]string{"bind", "x", "nobody"}, 3}, {[]string{"bind", "y", "looker"}, 2}, {[]string{"bind", "x"}, 2}} {
		if code := runAgent(c.args, &stdout, &stderr, localizer{}, home); code != c.code {
			t.Errorf("%v: code=%d stderr=%s", c.args, code, stderr.String())
		}
	}
	stdout.Reset()
	if code := runAgent([]string{"bind", "--list", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 || strings.TrimSpace(stdout.String()) != `{"bindings":{"x":"looker"},"schema_version":1}` {
		t.Fatalf("code=%d %s", code, stdout.String())
	}
	if info, err := os.Stat(agentBindingsPath(home)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("bindings file: %v %v", info, err)
	}
	stdout.Reset()
	if runAgent([]string{"bind", "--unset", "x"}, &stdout, &stderr, localizer{}, home) != 0 || runAgent([]string{"bind", "--list"}, &stdout, &stderr, localizer{}, home) != 0 || stdout.Len() != 0 {
		t.Fatalf("after unset: %s", stdout.String())
	}
}

func TestAgentFlowRefusesBeforeCreatingASession(t *testing.T) {
	home := promptTestSetup(t, nil)
	project := flowProject(t, twoStepFlow)
	writeAgentTeam(t, filepath.Join(project, ".cerne", "flows"), "broken", "version: 1\n")
	writeAgentTeam(t, filepath.Join(project, ".cerne", "flows"), "lonely", "name: lonely\nversion: 1.0.0\ndescription: d\nwhen_to_use: w\nsteps:\n  a:\n    requires: nobody-has-it\n    deliverable: d\n")
	writeAgentTeam(t, filepath.Join(project, ".cerne", "teams"), "looker2", "description: d\ncapabilities: [x]\ncoordination: single\nroles: [explorer]\n")
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--flow", "two"}, 2, "--flow needs --prompt"},
		{[]string{"--flow", "two", "--prompt", "g", "--team", "looker"}, 2, "--flow needs --prompt"},
		{[]string{"--prompt", "g", "--role", "assistant", "--budget", "5"}, 2, "needs --flow"},
		{[]string{"--flow", "missing", "--prompt", "g"}, 3, "agent-flow-not-found"},
		{[]string{"--flow", "broken", "--prompt", "g"}, 2, "flow-"},
		{[]string{"--flow", "two", "--prompt", "g", "--approve", "look"}, 2, "no step look that waits"},
		{[]string{"--flow", "two", "--prompt", "g"}, 2, "cerne agent bind x TEAM"},
		{[]string{"--flow", "lonely", "--prompt", "g"}, 2, "no team declares nobody-has-it"},
	} {
		var stdout, stderr bytes.Buffer
		if code := runAgent(c.args, &stdout, &stderr, localizer{}, home); code != c.code || !strings.Contains(stderr.String(), c.want) {
			t.Errorf("%v: code=%d stderr=%s", c.args, code, stderr.String())
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(home, ".cerne", "agent", "sessions")); len(entries) != 0 {
		t.Fatalf("a refused flow left %d sessions", len(entries))
	}
}

func TestAgentFlowPausesWithoutATerminalAndResumesWithApprove(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{deliverStep("found it"), deliverStep("looks right")})
	flowProject(t, twoStepFlow)
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--flow", "two", "--prompt", "check the thing", "--model", "m", "--budget", "1000", "--json"}, &stdout, &stderr, localizer{}, home); code != 2 {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	var paused struct {
		Status    string
		SessionID string `json:"session_id"`
		Pause     struct{ Reason string }
		Bindings  map[string]string
		Budget    struct{ Limit, Used int }
	}
	if err := json.Unmarshal(stdout.Bytes(), &paused); err != nil || paused.Pause.Reason != "approval" || paused.Bindings["y"] != "checker" || paused.Budget.Limit != 1000 || paused.Budget.Used != 12 {
		t.Fatalf("%s %v", stdout.String(), err)
	}
	if !strings.Contains(stderr.String(), "look.1 (looker): completed") || strings.Contains(stderr.String(), "80%") {
		t.Errorf("progress lines=%s", stderr.String())
	}
	stdout.Reset()
	if code := runAgent([]string{"--resume", paused.SessionID, "--approve", "check", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	var done struct {
		Status string
		Tasks  []struct{ Step, Status string }
		Final  []struct {
			Step     string
			Delivery struct{ Summary string }
		}
		Usage struct {
			InputTokens int `json:"input_tokens"`
		}
	}
	if err := json.Unmarshal(stdout.Bytes(), &done); err != nil || done.Status != "completed" || len(done.Tasks) != 2 || len(done.Final) != 1 || done.Final[0].Delivery.Summary != "looks right" || done.Usage.InputTokens != 20 {
		t.Fatalf("%s %v", stdout.String(), err)
	}
}

func TestFlowConsoleAsksAPauseUntilTheAnswerIsValid(t *testing.T) {
	in, typing := io.Pipe()
	var out bytes.Buffer
	console := newFlowConsole(&out, false)
	console.listen(in)
	// typeLine sends a line once a new question waits for it, so the line is not taken as a command.
	var answered chan string
	typeLine := func(line string) {
		for {
			console.mu.Lock()
			question := console.pending
			console.mu.Unlock()
			if question != nil && question != answered {
				answered = question
				break
			}
			time.Sleep(time.Millisecond)
		}
		fmt.Fprintln(typing, line)
	}
	decide := console.decide(context.Background())
	approval := board.Board{Pause: &board.Pause{Reason: "approval", TaskID: "plan.1"}}
	go func() { typeLine("7"); typeLine("/stop") }()
	if decision, ok := decide(approval); !ok || decision.Choice != "refuse" || decision.TaskID != "plan.1" || decision.Source != "user" {
		t.Fatalf("approval decision=%+v ok=%v", decision, ok)
	}
	if strings.Count(out.String(), "1) approve") != 1 || !strings.Contains(out.String(), "Type a number from 1 to 2: ") {
		t.Fatalf("an invalid answer should not repeat the whole question: %q", out.String())
	}
	budget := board.Board{Pause: &board.Pause{Reason: "budget"}, Used: 100, Limits: flows.Limits{Budget: 100}}
	go func() { typeLine("1"); typeLine("50"); typeLine("1"); typeLine("500") }()
	if decision, ok := decide(budget); !ok || decision.Choice != "increase" || decision.Value != "500" {
		t.Fatalf("budget decision=%+v ok=%v out=%s", decision, ok, out.String())
	}
	typing.Close()
	if _, ok := decide(approval); ok {
		t.Fatal("ended input still answered")
	}
}

func TestFlowConsoleRedrawsInPlaceButNotOverAQuestion(t *testing.T) {
	var out bytes.Buffer
	console := newFlowConsole(&out, false)
	console.ansi = true
	b := board.Board{Goal: "g", Tasks: []board.Task{{ID: "look.1", Team: "looker", State: "running"}}}
	console.draw(b)
	lines := strings.Count(out.String(), "\n")
	out.Reset()
	b.Tasks[0].State = "completed"
	console.draw(b)
	if !strings.HasPrefix(out.String(), fmt.Sprintf("\x1b[%dA\x1b[J", lines)) || !strings.Contains(out.String(), "completed") {
		t.Fatalf("redraw=%q", out.String())
	}
	out.Reset()
	console.pending = make(chan string, 1)
	console.draw(b)
	if out.Len() != 0 {
		t.Fatalf("drew over a question: %q", out.String())
	}
}

func TestFlowConsoleWarnsOnceAtTheBudgetMark(t *testing.T) {
	var out bytes.Buffer
	console := newFlowConsole(&out, false)
	b := board.Board{Warned: true}
	console.draw(b)
	console.draw(b)
	if strings.Count(out.String(), "80%") != 1 {
		t.Fatalf("out=%q", out.String())
	}
}

func TestApprovalPauseShowsWhatTheStepStartsFrom(t *testing.T) {
	b := board.Board{Pause: &board.Pause{Reason: "approval", TaskID: "execute.1"}, Tasks: []board.Task{{ID: "execute.1", Inputs: []string{"Result of plan: change the loop to start at 0"}}}}
	if text := pauseText(b); !strings.Contains(text, "Result of plan: change the loop") {
		t.Fatalf("text=%q", text)
	}
}
