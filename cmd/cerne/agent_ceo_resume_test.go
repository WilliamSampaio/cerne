package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
)

// crashAfter cuts the session log right after the first line holding marker, as if the process died there.
func crashAfter(t *testing.T, home, id, marker string) {
	t.Helper()
	path := filepath.Join(home, ".cerne", "agent", "sessions", id+".jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")
	for i, line := range lines {
		if strings.Contains(line, marker) {
			if err := os.WriteFile(path, []byte(strings.Join(lines[:i+1], "")), 0o600); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("no %s in the log", marker)
}

func sessionOf(t *testing.T, stdout string) string {
	t.Helper()
	var result struct {
		SessionID string `json:"session_id"`
	}
	if json.Unmarshal([]byte(stdout), &result) != nil || result.SessionID == "" {
		t.Fatalf("no session id in %s", stdout)
	}
	return result.SessionID
}

// TestCEOResumesAfterDyingInResearchOrCouncil: the cut-off call comes back interrupted, the rest of the conversation
// and the records before it stay (FR-025, SC-004).
func TestCEOResumesAfterDyingInResearchOrCouncil(t *testing.T) {
	for _, kind := range []string{"research_started", "council_started"} {
		t.Run(kind, func(t *testing.T) {
			home := promptTestSetup(t, nil)
			var mu sync.Mutex
			var resumed []string // the CEO's tool results after the resume
			agentConnection = func(string) conn.Connection {
				return fake.Func(func(_ context.Context, request conn.Request) ([]conn.Event, error) {
					role := strings.SplitN(strings.SplitN(request.Instructions, "as the ", 2)[1], " role", 2)[0]
					results := toolResults(request)
					switch role {
					case "ceo":
						if len(results) > 0 && results[len(results)-1] == "interrupted" {
							mu.Lock()
							resumed = results
							mu.Unlock()
							if request.Items[0].Text != "pick a database" {
								t.Errorf("conversation lost: %q", request.Items[0].Text)
							}
							return []conn.Event{{Type: conn.TextDelta, Text: "resumed"}, {Type: conn.Final, Status: conn.Completed}}, nil
						}
						switch len(results) {
						case 0:
							return callEvents("ask_research", map[string]string{"question": "which database?"}), nil
						case 1:
							return callEvents("ask_council", map[string]string{"question": "which database?", "dossier": "dos-1"}), nil
						}
						return []conn.Event{{Type: conn.TextDelta, Text: "sqlite"}, {Type: conn.Final, Status: conn.Completed}}, nil
					case "researcher":
						return deliverWith("dossier", map[string]any{"question": "which database?", "facts": []map[string]any{{"claim": "sqlite is small", "sources": []string{"https://sqlite.org"}}}, "against": []any{}, "gaps": []string{}, "sources": []any{}}), nil
					}
					return deliverWith("opinion", map[string]any{"recommendation": "sqlite", "risks": []string{}, "assumptions": []string{}, "question": nil}), nil
				})
			}
			useAgentCWD(t, t.TempDir())
			code, stdout, stderr := ceoRun(t, home, "--prompt", "pick a database", "--model", "m", "--json")
			if code != 0 {
				t.Fatalf("%d %s %s", code, stdout, stderr)
			}
			id := sessionOf(t, stdout)
			crashAfter(t, home, id, `"type":"`+kind+`"`)
			if code, stdout, stderr := ceoRun(t, home, "--resume", id, "--prompt", "go on", "--json"); code != 0 || !strings.Contains(stdout, "resumed") {
				t.Fatalf("resume: %d %s %s", code, stdout, stderr)
			}
			if want := map[string]int{"research_started": 1, "council_started": 2}[kind]; len(resumed) != want {
				t.Fatalf("results after resume: %q", resumed)
			}
			if kind == "council_started" && !strings.Contains(resumed[0], `"dossier_id":"dos-1"`) {
				t.Fatalf("the dossier before the crash is lost: %q", resumed[0])
			}
		})
	}
}

// TestCEORecordedProposalHoldsAfterACrashAndACatalogChange: a flow or a team removed after the proposal still runs
// as proposed (FR-025).
func TestCEORecordedProposalHoldsAfterACrashAndACatalogChange(t *testing.T) {
	t.Run("flow", func(t *testing.T) {
		home := promptTestSetup(t, []fake.Step{
			proposeStep(`{"mode":"flow","flow":{"name":"two"},"goal":"check the thing","criteria":["verdict given"],"reason":"needs look then check"}`),
			deliverStep("found it"), deliverStep("looks right"),
			{Events: []conn.Event{{Type: conn.TextDelta, Text: "Done."}, {Type: conn.Final, Status: conn.Completed}}},
		})
		project := flowProject(t, strings.Replace(twoStepFlow, "    approval: user\n", "", 1))
		code, stdout, stderr := ceoRun(t, home, "--prompt", "check the thing", "--model", "m", "--json")
		if code != 2 {
			t.Fatalf("%d %s %s", code, stdout, stderr)
		}
		id := sessionOf(t, stdout)
		crashAfter(t, home, id, `"type":"proposal"`)
		if err := os.Remove(filepath.Join(project, ".cerne", "flows", "two.yaml")); err != nil {
			t.Fatal(err)
		}
		if code, stdout, stderr := ceoRun(t, home, "--resume", id, "--approve-plan", "--json"); code != 0 || !strings.Contains(stdout, `"status":"completed"`) {
			t.Fatalf("approve: %d %s %s", code, stdout, stderr)
		}
	})
	t.Run("team", func(t *testing.T) {
		home := promptTestSetup(t, []fake.Step{
			proposeStep(`{"mode":"team","team":"fixer","goal":"fix it","criteria":["tests pass"],"reason":"a small change"}`),
			deliverStep("fixed"),
		})
		project := t.TempDir()
		useAgentCWD(t, project)
		writeAgentTeam(t, filepath.Join(project, ".cerne", "teams"), "fixer", "description: d\ncapabilities: [fix]\ncoordination: single\nroles: [assistant]\n")
		code, stdout, stderr := ceoRun(t, home, "--prompt", "fix it", "--model", "m", "--json")
		if code != 2 || !strings.Contains(stdout, "plan_approval") {
			t.Fatalf("%d %s %s", code, stdout, stderr)
		}
		id := sessionOf(t, stdout)
		if err := os.Remove(filepath.Join(project, ".cerne", "teams", "fixer.yaml")); err != nil {
			t.Fatal(err)
		}
		// No terminal and no --allow edit: nobody could approve the edits, so it stops before spending and stays pending.
		if code, stdout, stderr := ceoRun(t, home, "--resume", id, "--approve-plan", "--json"); code != 2 || !strings.Contains(stderr, "agent-approval-unavailable") {
			t.Fatalf("approve without --allow: %d %s %s", code, stdout, stderr)
		}
		if code, stdout, stderr := ceoRun(t, home, "--resume", id, "--approve-plan", "--allow", "edit", "--json"); code != 0 || !strings.Contains(stdout, `"summary":"fixed"`) {
			t.Fatalf("approve: %d %s %s", code, stdout, stderr)
		}
	})
}

// TestCEOFlowResumesAfterACrashMidFlow: the flow goes on from the board, a step cut off while it could change files
// waits for the person, and the result still carries the proposal.
func TestCEOFlowResumesAfterACrashMidFlow(t *testing.T) {
	text := func(s string) fake.Step {
		return fake.Step{Events: []conn.Event{{Type: conn.TextDelta, Text: s}, {Type: conn.Final, Status: conn.Completed}}}
	}
	home := promptTestSetup(t, []fake.Step{
		proposeStep(`{"mode":"flow","flow":{"name":"two"},"goal":"check the thing","criteria":["verdict given"],"reason":"needs look then check"}`),
		deliverStep("found it"), deliverStep("looks right"), text("Done."),
		text("Check was cut off."), deliverStep("checked again"), text("Done after the crash."),
	})
	flowProject(t, strings.Replace(twoStepFlow, "    approval: user\n", "", 1))
	code, stdout, stderr := ceoRun(t, home, "--prompt", "check the thing", "--model", "m", "--json")
	if code != 2 {
		t.Fatalf("%d %s %s", code, stdout, stderr)
	}
	id := sessionOf(t, stdout)
	if code, stdout, stderr := ceoRun(t, home, "--resume", id, "--approve-plan", "--json"); code != 0 {
		t.Fatalf("approve: %d %s %s", code, stdout, stderr)
	}
	crashAfter(t, home, id, `"type":"subagent_started","agent":"a2"`) // look is done, check is running
	code, stdout, stderr = ceoRun(t, home, "--resume", id, "--json")
	if code != 2 || !strings.Contains(stdout, `"reason":"interrupted_write"`) || !strings.Contains(stdout, `"proposal_id":"p-1"`) {
		t.Fatalf("resume: %d %s %s", code, stdout, stderr)
	}
	code, stdout, stderr = ceoRun(t, home, "--resume", id, "--retry-interrupted", "--json")
	if code != 0 || !strings.Contains(stdout, "checked again") || !strings.Contains(stdout, "Done after the crash.") {
		t.Fatalf("retry: %d %s %s", code, stdout, stderr)
	}
}
