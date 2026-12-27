package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

func callEvents(name string, arguments any) []conn.Event {
	data, _ := json.Marshal(arguments)
	return []conn.Event{{Type: conn.ToolCallDone, CallID: name, Name: name, Arguments: data}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 10, OutputTokens: 2}}}
}

func deliverWith(key string, value any) []conn.Event {
	return callEvents("deliver", map[string]any{"status": "completed", "summary": "done", "artifacts": []string{}, "evidence": []string{}, "open_items": []string{}, key: value})
}

func toolResults(request conn.Request) []string {
	var out []string
	for _, item := range request.Items {
		if item.Type == conn.ToolResult {
			out = append(out, item.Output)
		}
	}
	return out
}

// TestCEOResearchesAsksTheCouncilDecidesAndProposes walks the decision path of spec 039 with a fake model per role.
func TestCEOResearchesAsksTheCouncilDecidesAndProposes(t *testing.T) {
	home := promptTestSetup(t, nil)
	var mu sync.Mutex
	var failures []string
	fail := func(format string) { mu.Lock(); failures = append(failures, format); mu.Unlock() }
	agentConnection = func(string) conn.Connection {
		return fake.Func(func(_ context.Context, request conn.Request) ([]conn.Event, error) {
			role := strings.SplitN(strings.SplitN(request.Instructions, "as the ", 2)[1], " role", 2)[0]
			results := toolResults(request)
			switch role {
			case "ceo":
				switch len(results) {
				case 0:
					return callEvents("ask_research", map[string]string{"question": "which database?"}), nil
				case 1:
					if !strings.Contains(results[0], `"dossier_id":"dos-1"`) || !strings.Contains(results[0], "sqlite is small") {
						fail("research result: " + results[0])
					}
					return callEvents("ask_council", map[string]string{"question": "which database?", "dossier": "dos-1"}), nil
				case 2:
					if !strings.Contains(results[1], `"opinion_id":"op-1-skeptic"`) || strings.Count(results[1], `"status":"completed"`) != 3 {
						fail("council result: " + results[1])
					}
					return callEvents("decide", map[string]any{"question": "which database?", "dossier": "dos-1", "opinions": []string{"op-1-skeptic"}, "choice": "sqlite", "reason": "small and enough", "task_id": "none"}), nil // a filled-in task_id outside a pause is ignored
				case 3:
					if !strings.Contains(results[2], "dec-1") {
						fail("decide result: " + results[2])
					}
					return callEvents("propose", map[string]any{"mode": "team", "team": "explore", "goal": "find where sqlite fits", "criteria": []string{"tests pass"}, "reason": "decided in dec-1", "decisions": []string{"dec-1"}}), nil
				}
			case "researcher":
				if !slices.ContainsFunc(request.Tools, func(tool conn.Tool) bool { return tool.Name == "web_fetch" }) {
					fail("researcher has no web_fetch")
				}
				if len(results) == 0 { // a fact without a source is refused and goes back to Research
					return deliverWith("dossier", map[string]any{"question": "which database?", "facts": []map[string]any{{"claim": "sqlite is small"}}}), nil
				}
				if !strings.Contains(results[0], "needs a claim and at least one source") {
					fail("dossier rejection: " + results[0])
				}
				return deliverWith("dossier", map[string]any{"question": "which database?", "facts": []map[string]any{{"claim": "sqlite is small", "sources": []string{"https://sqlite.org"}}}, "against": []any{}, "gaps": []string{}, "sources": []any{}}), nil
			case "explorer": // the read-only team starts at once and sees the decision, not only its id
				if !strings.Contains(request.Items[0].Text, `Decision dec-1 on "which database?": sqlite. Reason: small and enough`) {
					fail("team did not get the decision: " + request.Items[0].Text)
				}
				return callEvents("deliver", map[string]any{"status": "completed", "summary": "fits in session", "artifacts": []string{}, "evidence": []string{"ok"}, "open_items": []string{}}), nil
			case "pragmatist", "skeptic", "user-advocate":
				if !strings.Contains(request.Items[0].Text, "sqlite is small") {
					fail(role + " did not get the dossier")
				}
				return deliverWith("opinion", map[string]any{"recommendation": "sqlite", "risks": []string{}, "assumptions": []string{}, "question": nil}), nil
			}
			fail("unexpected request from " + role)
			return []conn.Event{{Type: conn.TextDelta, Text: "?"}, {Type: conn.Final, Status: conn.Completed}}, nil
		})
	}
	useAgentCWD(t, t.TempDir())
	code, stdout, stderr := ceoRun(t, home, "--prompt", "pick a database and use it", "--model", "m", "--json")
	if code != 0 || !strings.Contains(stdout, `"summary":"fits in session"`) {
		t.Fatalf("%d %s %s", code, stdout, stderr)
	}
	if len(failures) > 0 {
		t.Fatal(strings.Join(failures, "\n"))
	}
	var result struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal([]byte(stdout), &result)
	events, _, _ := session.Read(filepath.Join(home, ".cerne", "agent", "sessions", result.SessionID+".jsonl"))
	var kinds []string
	for _, event := range events {
		if strings.HasPrefix(event.Type, "research_") || strings.HasPrefix(event.Type, "council_") || event.Type == "decision_recorded" || event.Type == "proposal" {
			kinds = append(kinds, event.Type)
		}
	}
	if got := strings.Join(kinds, ","); got != "research_started,research_finished,council_started,council_finished,decision_recorded,proposal" {
		t.Fatal(got)
	}
}

func TestCEOResearchRoundsAndUnknownIDs(t *testing.T) {
	home := promptTestSetup(t, nil)
	var last string
	agentConnection = func(string) conn.Connection {
		return fake.Func(func(_ context.Context, request conn.Request) ([]conn.Event, error) {
			results := toolResults(request)
			if !strings.Contains(request.Instructions, "as the ceo role") {
				return deliverWith("dossier", map[string]any{"question": "q", "facts": []any{}}), nil
			}
			switch len(results) {
			case 0, 1, 2:
				return callEvents("ask_research", map[string]string{"question": "q"}), nil
			case 3:
				return callEvents("decide", map[string]any{"question": "q", "dossier": "dos-9", "choice": "c", "reason": "r"}), nil
			case 4:
				return callEvents("propose", map[string]any{"mode": "team", "team": "council", "goal": "g", "criteria": []string{"c"}, "reason": "r"}), nil
			}
			last = strings.Join(results[2:], "\n")
			return []conn.Event{{Type: conn.TextDelta, Text: "ok"}, {Type: conn.Final, Status: conn.Completed}}, nil
		})
	}
	useAgentCWD(t, t.TempDir())
	if code, stdout, stderr := ceoRun(t, home, "--prompt", "q", "--model", "m", "--json"); code != 0 {
		t.Fatalf("%d %s %s", code, stdout, stderr)
	}
	for _, want := range []string{"research-rounds-exceeded", `no dossier or opinion "dos-9"`, "team council is the CEO's own"} {
		if !strings.Contains(last, want) {
			t.Errorf("missing %q in:\n%s", want, last)
		}
	}
}

// TestCEORetriesAFailedStepOnceThenThePersonDecides: FR-021 on a flow the CEO proposed.
func TestCEORetriesAFailedStepOnceThenThePersonDecides(t *testing.T) {
	home := promptTestSetup(t, nil)
	flowProject(t, strings.Replace(twoStepFlow, "    approval: user\n", "", 1))
	var mu sync.Mutex
	consulted, looks, recommended := 0, 0, 0
	agentConnection = func(string) conn.Connection {
		return fake.Func(func(_ context.Context, request conn.Request) ([]conn.Event, error) {
			mu.Lock()
			defer mu.Unlock()
			role := strings.SplitN(strings.SplitN(request.Instructions, "as the ", 2)[1], " role", 2)[0]
			first := request.Items[0].Text
			switch {
			case role == "ceo" && strings.Contains(first, "paused and the person decides"): // T022: only a recommendation
				for _, tool := range request.Tools {
					if tool.Name == "decide" {
						t.Error("the recommendation turn offers decide")
					}
				}
				recommended++
				return []conn.Event{{Type: conn.TextDelta, Text: "Skip it: the read keeps failing."}, {Type: conn.Final, Status: conn.Completed}}, nil
			case role == "ceo" && strings.Contains(first, "paused: failed_twice"):
				if len(toolResults(request)) > 0 {
					return []conn.Event{{Type: conn.TextDelta, Text: "retried"}, {Type: conn.Final, Status: conn.Completed}}, nil
				}
				consulted++
				return callEvents("decide", map[string]any{"question": "retry look?", "choice": "retry", "reason": "a flaky read", "task_id": "look.2"}), nil
			case role == "ceo":
				return callEvents("propose", map[string]any{"mode": "flow", "flow": map[string]string{"name": "two"}, "goal": "check the thing", "criteria": []string{"verdict"}, "reason": "two stages"}), nil
			case role == "explorer":
				looks++
				return callEvents("deliver", map[string]any{"status": "failed", "summary": "could not read", "artifacts": []string{}, "evidence": []string{}, "open_items": []string{}}), nil
			}
			return []conn.Event{{Type: conn.TextDelta, Text: "?"}, {Type: conn.Final, Status: conn.Completed}}, nil
		})
	}
	code, stdout, stderr := ceoRun(t, home, "--prompt", "check the thing", "--model", "m", "--json")
	var paused struct {
		SessionID string `json:"session_id"`
	}
	if code != 2 || json.Unmarshal([]byte(stdout), &paused) != nil {
		t.Fatalf("%d %s %s", code, stdout, stderr)
	}
	code, stdout, stderr = ceoRun(t, home, "--resume", paused.SessionID, "--approve-plan")
	if code != 2 || !strings.Contains(stdout, "failed twice") || !strings.Contains(stderr, "ceo   Skip it: the read keeps failing.") || strings.Contains(stdout, "ceo   ") {
		t.Fatalf("the second failed_twice goes to the person with the CEO's recommendation: %d %s %s", code, stdout, stderr)
	}
	if consulted != 1 || looks < 3 || recommended != 1 {
		t.Fatalf("consulted=%d looks=%d recommended=%d", consulted, looks, recommended)
	}
	events, _, _ := session.Read(filepath.Join(home, ".cerne", "agent", "sessions", paused.SessionID+".jsonl"))
	found := false
	for _, event := range events {
		if event.Type == "flow_decision" && strings.Contains(string(event.Data), `"source":"ceo"`) && strings.Contains(string(event.Data), `"decision_id":"dec-1"`) {
			found = true
		}
	}
	if !found {
		t.Fatal("no flow_decision from the CEO with its decision id")
	}
}

// TestCEOAmendsTheRunningFlowWhenThePersonApproves: FR-022, a message during the flow becomes an amendment.
func TestCEOAmendsTheRunningFlowWhenThePersonApproves(t *testing.T) {
	log, err := session.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	two := flows.Flow{Name: "two", Version: "1.0.0", Description: "d", WhenToUse: "w", Limits: flows.Limits{Returns: 3}, Steps: []flows.Step{{ID: "look", Requires: "x", Deliverable: "facts"}}}
	if err := log.Append("flow_started", 0, map[string]any{"flow": "two", "definition": two, "goal": "g", "bindings": map[string]string{"x": "looker"}, "limits": two.Limits}); err != nil {
		t.Fatal(err)
	}
	model := fake.Func(func(_ context.Context, request conn.Request) ([]conn.Event, error) {
		if len(toolResults(request)) == 0 {
			if !strings.Contains(request.Items[0].Text, "add a docs step") || !strings.Contains(request.Items[0].Text, "Flow two") {
				t.Errorf("prompt: %s", request.Items[0].Text)
			}
			return callEvents("amend", map[string]any{"reason": "the person wants docs", "changes": []map[string]any{{"op": "add_step", "step": map[string]any{"id": "docs", "requires": "docs", "depends_on": []string{"look"}, "deliverable": "a README"}}}}), nil
		}
		return []conn.Event{{Type: conn.TextDelta, Text: "Added the docs step."}, {Type: conn.Final, Status: conn.Completed}}, nil
	})
	runtime := &harnessagent.Runtime{Connection: model, Log: log, Root: t.TempDir(), Roles: roles.Load("", ""), Teams: teams.Set{Teams: []teams.Team{{Name: "writer", Capabilities: []string{"docs"}}}},
		Model: func(string) (rolemodels.Binding, error) { return rolemodels.Binding{Model: "m"}, nil }, Limits: harnessagent.DefaultLimits, Scheduler: harnessagent.NewScheduler(4)}
	state := &ceoState{runtime: runtime, log: func() *session.Log { return log }}
	var out bytes.Buffer
	console := newFlowConsole(&out, false)
	input, typed := io.Pipe()
	console.listen(input)
	done := make(chan struct{})
	go func() { state.talk(context.Background(), console)("add a docs step"); close(done) }()
	answer := func(line string) {
		for waited := 0; ; waited++ { // the answer must reach the open question, not the command line
			console.mu.Lock()
			open := console.pending != nil
			console.mu.Unlock()
			if open {
				break
			}
			if waited > 500 {
				t.Fatal("the amendment was never asked")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := typed.Write([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	answer("how is it going?") // a message is not an answer: it goes on to the CEO and the question comes back
	answer("y")
	<-done
	typed.Close()
	events, _, _ := session.Read(log.Path)
	b := board.Project(events)
	if len(b.Flow.Steps) != 2 || b.Bindings["docs"] != "writer" {
		t.Fatalf("board after the amendment: %+v", b.Flow.Steps)
	}
	if text := out.String(); !strings.Contains(text, "+ step docs (docs, team writer): a README") || !strings.Contains(text, "ceo   Added the docs step.") ||
		!strings.Contains(text, "you   add a docs step") || strings.Count(text, "Apply it?") != 2 {
		t.Fatal(text)
	}
}
