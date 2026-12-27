package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

func deliverCall(id string, delivery map[string]any) []conn.Event {
	for _, key := range []string{"artifacts", "evidence", "open_items"} {
		if delivery[key] == nil {
			delivery[key] = []string{}
		}
	}
	args, _ := json.Marshal(delivery)
	return []conn.Event{{Type: conn.ToolCallDone, CallID: id, Name: DeliverTool, Arguments: args}, {Type: conn.Final, Status: conn.Completed}}
}

func hasTool(request conn.Request, name string) bool {
	for _, tool := range request.Tools {
		if tool.Name == name {
			return true
		}
	}
	return false
}

func eventsOf(t *testing.T, log *session.Log, kind string) []map[string]any {
	t.Helper()
	events, _, _ := session.Read(log.Path)
	var out []map[string]any
	for _, event := range events {
		if event.Type == kind {
			var data map[string]any
			_ = json.Unmarshal(event.Data, &data)
			data["agent"] = event.Agent
			out = append(out, data)
		}
	}
	return out
}

func TestScriptTeamPassesEachStepOnAndRetriesAnInvalidDelivery(t *testing.T) {
	team := teams.Team{Name: "check", Coordination: "script", Steps: []teams.Step{{Role: "explorer", Instruction: "find it"}, {Role: "reviewer", Instruction: "judge it"}}}
	task := teams.Task{Goal: "audit", AcceptanceCriteria: []string{"one"}, Inputs: []string{}}
	r, log := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		first := request.Items[0].Text
		if !strings.Contains(first, "Goal: audit\nAcceptance criteria:\n1. one") {
			t.Errorf("task block=%q", first)
		}
		if hasTool(request, DelegateTool) {
			t.Errorf("%s was offered delegate", role)
		}
		if role == "explorer" {
			if hasTool(request, DeliverTool) {
				t.Error("first step was offered deliver")
			}
			return done("found in a.go")
		}
		if !strings.Contains(first, "Result of the previous step:\nfound in a.go") {
			t.Errorf("second step did not see the first: %q", first)
		}
		if len(lastResults(request)) == 0 {
			return deliverCall("v1", map[string]any{"status": "completed", "summary": "s"})
		}
		if len(lastResults(request)) == 1 {
			if !strings.Contains(lastResults(request)[0].Output, "attempt 1 of 3") {
				t.Errorf("rejection=%q", lastResults(request)[0].Output)
			}
			return deliverCall("v2", map[string]any{"status": "completed", "summary": "s", "evidence": []string{"ok"}})
		}
		t.Error("the step went on after delivering")
		return done("")
	})
	var notices []string
	r.Notice = func(message string) { notices = append(notices, message) }
	result, err := r.RunTeam(t.Context(), team, task, rolemodels.Binding{})
	if want := "[a2 · reviewer · level 1] step 2 of 2 completed"; len(notices) != 4 || notices[3] != want {
		t.Errorf("notices=%q", notices)
	}
	if err != nil || result.Delivery.Status != "completed" || result.Attempts != 2 {
		t.Fatalf("%+v %v", result, err)
	}
	if got := eventsOf(t, log, "delivery_rejected"); len(got) != 1 {
		t.Fatalf("delivery_rejected=%v", got)
	}
	steps := eventsOf(t, log, "subagent_started")
	if len(steps) != 2 || steps[0]["step"] != 1.0 || steps[1]["step"] != 2.0 || steps[0]["depth"] != 1.0 {
		t.Fatalf("steps=%v", steps)
	}
	if started := eventsOf(t, log, "team_started"); len(started) != 1 || started[0]["coordination"] != "script" || started[0]["run"] != "main" {
		t.Fatalf("team_started=%v", started)
	}
}

func TestLeaderTeamDelegatesOnlyToItsRolesAndReturnsTheDelivery(t *testing.T) {
	team := teams.Team{Name: "ir", Coordination: "leader", Leader: "assistant", Roles: []string{"reviewer"}}
	r, log := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		results := lastResults(request)
		switch {
		case role == "reviewer":
			if hasTool(request, DelegateTool) || hasTool(request, DeliverTool) {
				t.Error("a member was offered delegate or deliver")
			}
			return done("looks fine")
		case request.Items[0].Text == "ship it": // the main agent, outside the team
			if len(results) == 0 {
				args, _ := json.Marshal(map[string]any{"team": "ir", "task": "make it", "criteria": []string{"tests pass"}})
				return []conn.Event{{Type: conn.ToolCallDone, CallID: "t1", Name: DelegateTool, Arguments: args}, {Type: conn.Final, Status: conn.Completed}}
			}
			if results[0].IsError || !strings.Contains(results[0].Output, `"status":"completed"`) {
				t.Errorf("team result=%+v", results[0])
			}
			return done("done")
		case len(results) == 0:
			if !hasTool(request, DeliverTool) || !hasTool(request, DelegateTool) {
				t.Error("the leader lacks deliver or delegate")
			}
			return []conn.Event{delegateCall("x", "explorer", "look"), {Type: conn.Final, Status: conn.Completed}}
		case len(results) == 1:
			if !results[0].IsError || !strings.Contains(results[0].Output, "not in team ir") {
				t.Errorf("explorer was not refused: %+v", results[0])
			}
			return []conn.Event{delegateCall("y", "reviewer", "review"), {Type: conn.Final, Status: conn.Completed}}
		default:
			return deliverCall("v", map[string]any{"status": "completed", "summary": "made", "evidence": []string{"go test ok"}})
		}
	})
	r.Teams = teams.Set{Teams: []teams.Team{team}}
	if _, err := mainAgent(r, "write").Run(t.Context(), "ship it"); err != nil {
		t.Fatal(err)
	}
	delivered := eventsOf(t, log, "team_delivered")
	if len(delivered) != 1 || delivered[0]["run"] != "t1" || delivered[0]["agent"] != "a1" {
		t.Fatalf("team_delivered=%v", delivered)
	}
}

func TestSingleTeamIsRemindedOnceThenFailsWithoutDelivery(t *testing.T) {
	team := teams.Team{Name: "solo", Coordination: "single", Roles: []string{"explorer"}}
	calls := 0
	r, log := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		calls++
		return done("I am done")
	})
	result, err := r.RunTeam(t.Context(), team, teams.Task{Goal: "g", AcceptanceCriteria: []string{}, Inputs: []string{}}, rolemodels.Binding{})
	if err != nil || result.Delivery.Status != "failed" || !strings.Contains(result.Delivery.Summary, "without calling deliver") || calls != 2 {
		t.Fatalf("%+v %v calls=%d", result, err, calls)
	}
	if got := eventsOf(t, log, "user_message"); len(got) != 2 || got[1]["text"] != deliverReminder {
		t.Fatalf("reminder=%v", got)
	}
}

func TestDeliveryFailsTheTeamAfterThreeInvalidAttempts(t *testing.T) {
	team := teams.Team{Name: "solo", Coordination: "single", Roles: []string{"explorer"}}
	r, _ := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		return deliverCall("v", map[string]any{"status": "completed", "summary": "s", "artifacts": []string{"missing.txt"}})
	})
	result, err := r.RunTeam(t.Context(), team, teams.Task{Goal: "g", AcceptanceCriteria: []string{}, Inputs: []string{}}, rolemodels.Binding{})
	if err != nil || result.Delivery.Status != "failed" || result.Attempts != 3 {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestDeliveryAcceptsAnArtifactInsideTheRoot(t *testing.T) {
	run := &teamRun{id: "main", team: teams.Team{Name: "x"}, task: teams.Task{AcceptanceCriteria: []string{}}, root: t.TempDir()}
	if err := os.WriteFile(filepath.Join(run.root, "out.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	log, _ := session.Create(t.TempDir())
	defer log.Close()
	if _, err := run.deliver(log, []byte(`{"status":"completed","summary":"s","artifacts":["out.md"],"evidence":[],"open_items":[]}`)); err != nil || !run.done() {
		t.Fatal(err)
	}
	if _, err := run.deliver(log, []byte(`{}`)); err == nil {
		t.Fatal("a second delivery was accepted")
	}
}

func TestTeamRefusesToStartBeyondTheDepthLimit(t *testing.T) {
	team := teams.Team{Name: "ir", Coordination: "leader", Leader: "assistant", Roles: []string{"reviewer"}}
	limits := DefaultLimits
	limits.MaxDepth = 1
	r, _ := testRuntime(t, limits, func(string, conn.Request) []conn.Event { return done("") })
	if _, err := r.runTeam(t.Context(), Agent{ID: "main", Access: "write"}, team, teams.Task{}, false, rolemodels.Binding{}, "t1"); err == nil || !strings.Contains(err.Error(), "depth limit is 1") {
		t.Fatalf("err=%v", err)
	}
	if _, err := r.RunTeam(t.Context(), team, teams.Task{}, rolemodels.Binding{}); err != nil {
		t.Fatalf("leader as main with depth 1: %v", err)
	}
}

func TestDelegateTeamChecksItsInputAndKeepsTheCallersAccess(t *testing.T) {
	team := teams.Team{Name: "solo", Coordination: "single", Roles: []string{"assistant"}}
	r, log := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		if hasTool(request, "edit_file") {
			t.Error("a member of a read caller was offered edit_file")
		}
		return deliverCall("v", map[string]any{"status": "returned", "summary": "s"})
	})
	r.Teams = teams.Set{Teams: []teams.Team{team}}
	caller := Agent{ID: "main", Role: "assistant", Access: "read"}
	for _, args := range []string{`{"role":"explorer","team":"solo","task":"t"}`, `{"task":"t"}`, `{"team":"nobody","task":"t"}`} {
		if _, err := r.delegate(t.Context(), caller, []byte(args)); err == nil {
			t.Errorf("%s was accepted", args)
		}
	}
	out, err := r.delegate(t.Context(), caller, []byte(`{"team":"solo","task":"t"}`))
	if err != nil || !strings.Contains(out, `"status":"returned"`) {
		t.Fatalf("%s %v", out, err)
	}
	if started := eventsOf(t, log, "subagent_started"); len(started) != 1 || started[0]["access"] != "read" {
		t.Fatalf("subagent_started=%v", started)
	}
}

func TestRunTeamAsRunsAtLevelOneWithItsOwnRunAndReportsUsage(t *testing.T) {
	single := teams.Team{Name: "solo", Coordination: "single", Roles: []string{"explorer"}}
	r, log := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		goal := strings.SplitN(strings.SplitN(request.Items[0].Text, "Goal: ", 2)[1], "\n", 2)[0]
		events := deliverCall("v", map[string]any{"status": "completed", "summary": goal})
		events[len(events)-1].Usage = conn.Usage{InputTokens: 7, OutputTokens: 2}
		return events
	})
	var mu sync.Mutex
	used := map[string]int{}
	r.OnUsage = func(agent string, usage conn.Usage) {
		mu.Lock()
		used[agent] += usage.InputTokens + usage.OutputTokens
		mu.Unlock()
	}
	var wg sync.WaitGroup
	results := make([]TeamResult, 2)
	for i, id := range []string{"t1", "t2"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			results[i], err = r.RunTeamAs(t.Context(), single, teams.Task{Goal: "goal " + id, AcceptanceCriteria: []string{}, Inputs: []string{}}, id)
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for i, id := range []string{"t1", "t2"} {
		if !strings.Contains(results[i].Delivery.Summary, "goal "+id) {
			t.Errorf("%s got %q", id, results[i].Delivery.Summary)
		}
	}
	runs := map[string]bool{}
	for _, started := range eventsOf(t, log, "subagent_started") {
		runs[started["call_id"].(string)] = true
		if started["depth"] != 1.0 || started["parent"] != "main" {
			t.Errorf("subagent_started=%v", started)
		}
	}
	delivered := eventsOf(t, log, "team_delivered")
	if !runs["t1"] || !runs["t2"] || len(delivered) != 2 || delivered[0]["run"] == delivered[1]["run"] {
		t.Fatalf("runs=%v delivered=%v", runs, delivered)
	}
	if len(used) != 2 || used["a1"] != 9 || used["a2"] != 9 {
		t.Fatalf("usage=%v", used)
	}
	for _, response := range eventsOf(t, log, "model_response") {
		if usage, ok := response["usage"].(map[string]any); !ok || usage["input_tokens"] != 7.0 {
			t.Fatalf("model_response=%v", response)
		}
	}
	leader := teams.Team{Name: "ir", Coordination: "leader", Leader: "assistant", Roles: []string{"reviewer"}}
	limits := DefaultLimits
	limits.MaxDepth = 1
	r2, _ := testRuntime(t, limits, func(string, conn.Request) []conn.Event { return done("") })
	if _, err := r2.RunTeamAs(t.Context(), leader, teams.Task{}, "t3"); err == nil || !strings.Contains(err.Error(), "depth limit") {
		t.Fatalf("leader beyond depth: %v", err)
	}
}

func TestPanelRunsMembersAtOnceAndKeepsGoingWhenOneFails(t *testing.T) {
	team := teams.Team{Name: "council", Coordination: "panel", Roles: []string{"explorer", "planner"}}
	task := teams.Task{Goal: "choose", AcceptanceCriteria: []string{}, Inputs: []string{}}
	var started sync.WaitGroup
	started.Add(2)
	var once sync.Map
	r, log := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		if _, seen := once.LoadOrStore(role, true); !seen {
			started.Done()
			started.Wait() // both members must be at work together, or this never returns
		}
		if !strings.Contains(request.Items[0].Text, "Goal: choose") || !strings.Contains(request.Items[0].Text, "members of the council panel") {
			t.Errorf("%s task=%q", role, request.Items[0].Text)
		}
		if role == "planner" {
			return done("no delivery") // reminded once, then the member fails
		}
		return deliverCall("d", map[string]any{"status": "completed", "summary": "go with A"})
	})
	result, err := r.RunTeamAs(context.Background(), team, task, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if result.Delivery.Status != "completed" || len(result.Members) != 2 || result.Members[0].Delivery.Summary != "go with A" || result.Members[1].Delivery.Status != "failed" {
		t.Fatalf("%+v", result)
	}
	if !strings.Contains(result.Delivery.Summary, "explorer (completed): go with A") || len(result.Delivery.OpenItems) != 1 {
		t.Fatalf("%+v", result.Delivery)
	}
	delivered := eventsOf(t, log, "team_delivered")
	if last := delivered[len(delivered)-1]; last["run"] != "t1" || last["members"] == nil {
		t.Fatalf("%v", delivered)
	}
}

func TestPanelRefusesAMemberThatCanDoMoreThanRead(t *testing.T) {
	r, _ := testRuntime(t, DefaultLimits, func(string, conn.Request) []conn.Event { return done("") })
	team := teams.Team{Name: "p", Coordination: "panel", Roles: []string{"explorer", "reviewer"}}
	if _, err := r.RunTeamAs(context.Background(), team, teams.Task{Goal: "g"}, "t1"); err == nil || !strings.Contains(err.Error(), "team-panel-invalid") {
		t.Fatal(err)
	}
}

func TestPanelStopsEveryMemberOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var started sync.WaitGroup
	started.Add(2)
	go func() { started.Wait(); cancel() }()
	r, log := testRuntime(t, DefaultLimits, func(string, conn.Request) []conn.Event {
		started.Done()
		return nil // wait until cancelled
	})
	team := teams.Team{Name: "p", Coordination: "panel", Roles: []string{"explorer", "planner"}}
	if _, err := r.RunTeamAs(ctx, team, teams.Task{Goal: "g"}, "t1"); err == nil {
		t.Fatal("no error after cancel")
	}
	if len(eventsOf(t, log, "team_interrupted")) != 1 {
		t.Fatal("panel not marked interrupted")
	}
}
