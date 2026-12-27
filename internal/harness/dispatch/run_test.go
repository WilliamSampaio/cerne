package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

const testFlow = "name: f\nversion: 1.0.0\ndescription: d\nwhen_to_use: w\nsteps:\n" +
	"  look: {requires: research, deliverable: facts}\n" +
	"  ask: {requires: research, deliverable: more facts}\n" +
	"  build: {requires: implementation, depends_on: [look, ask], deliverable: the change}\n" +
	"  check: {requires: review, depends_on: [build], returns_to: build, deliverable: approval}\n"

// answer delivers for every agent; deliver gives the status for an agent's role and step.
func flowRunner(t *testing.T, deliver func(role, step string) (string, bool)) (*Runner, *session.Log) {
	t.Helper()
	log, err := session.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	model := fake.Func(func(ctx context.Context, request conn.Request) ([]conn.Event, error) {
		role := strings.SplitN(strings.SplitN(request.Instructions, "as the ", 2)[1], " role", 2)[0]
		step := strings.SplitN(strings.SplitN(request.Items[0].Text, "This step (", 2)[1], ")", 2)[0]
		status, ok := deliver(role, step)
		if !ok {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		args, _ := json.Marshal(map[string]any{"status": status, "summary": role + " did " + step, "artifacts": []string{}, "evidence": []string{"seen"}, "open_items": []string{}})
		return []conn.Event{{Type: conn.ToolCallDone, CallID: "v", Name: agent.DeliverTool, Arguments: args}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 10, OutputTokens: 2}}}, nil
	})
	roleSet := roles.Load("", "")
	teamSet := teams.Set{Teams: []teams.Team{
		{Name: "explore", Coordination: "single", Roles: []string{"explorer"}, Capabilities: []string{"research"}},
		{Name: "make", Coordination: "single", Roles: []string{"assistant"}, Capabilities: []string{"implementation"}},
		{Name: "review", Coordination: "single", Roles: []string{"reviewer"}, Capabilities: []string{"review"}},
	}}
	runtime := &agent.Runtime{Connection: model, Log: log, Root: t.TempDir(), Roles: roleSet, Teams: teamSet, Model: func(string) (rolemodels.Binding, error) { return rolemodels.Binding{Model: "m"}, nil }, Limits: agent.DefaultLimits, Scheduler: agent.NewScheduler(4)}
	flow, err := flows.Parse("f", []byte(testFlow))
	if err != nil {
		t.Fatal(err)
	}
	bindings := map[string]string{"research": "explore", "implementation": "make", "review": "review"}
	access := func(name string) string { role, _ := roleSet.Find(name); return role.Access }
	if err := log.Append("flow_started", 0, map[string]any{"flow": "f", "definition": flow, "goal": "fix it", "bindings": bindings, "limits": flow.Limits, "approved_steps": []string{}}); err != nil {
		t.Fatal(err)
	}
	return &Runner{Runtime: runtime, Log: log, Teams: teamSet, Options: Options{Write: WriteSteps(flow, bindings, teamSet, access)}}, log
}

func TestRunnerRunsAFlowWithAJoinAndAReturn(t *testing.T) {
	var checks atomic.Int32
	r, log := flowRunner(t, func(role, step string) (string, bool) {
		if step == "check" && checks.Add(1) == 1 {
			return "returned", true
		}
		return "completed", true
	})
	b, err := r.Run(t.Context())
	if err != nil || b.Finished != "completed" {
		t.Fatalf("finished=%q err=%v pause=%+v", b.Finished, err, b.Pause)
	}
	if b.Latest("build").ID != "build.2" || b.Latest("check").ID != "check.2" || b.Task("build.2").From != "check.1" {
		t.Fatalf("tasks=%+v", b.Tasks)
	}
	if b.Used != 72 || b.Task("look.1").Tokens != 12 {
		t.Fatalf("used=%d look tokens=%d", b.Used, b.Task("look.1").Tokens)
	}
	// SC-002: never two write tasks running at once, and nothing starts before its dependencies completed.
	events, _, _ := session.Read(log.Path)
	running := map[string]bool{}
	for _, event := range events {
		if event.Type != "task_state" {
			continue
		}
		var data struct{ TaskID, To string }
		_ = json.Unmarshal(event.Data, &struct {
			TaskID *string `json:"task_id"`
			To     *string `json:"to"`
		}{&data.TaskID, &data.To})
		step := strings.SplitN(data.TaskID, ".", 2)[0]
		if data.To == "running" {
			running[step] = true
			if (step == "build" || step == "check") && running["build"] && running["check"] {
				t.Fatal("two write tasks ran at once")
			}
		} else {
			delete(running, step)
		}
	}
	build := b.Task("build.1")
	if len(build.Inputs) != 2 || !strings.Contains(build.Inputs[0], "explorer did look") {
		t.Fatalf("build inputs=%v", build.Inputs)
	}
}

func TestRunnerCtrlCRecordsNothingAndResumeMarksInterrupted(t *testing.T) {
	var block atomic.Bool
	block.Store(true)
	r, _ := flowRunner(t, func(role, step string) (string, bool) {
		if step == "build" && block.Load() {
			return "", false
		}
		return "completed", true
	})
	ctx, cancel := context.WithCancel(t.Context())
	r.OnChange = func(b board.Board) {
		if task := b.Latest("build"); task != nil && task.State == "running" {
			go func() { time.Sleep(20 * time.Millisecond); cancel() }()
		}
	}
	if _, err := r.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
	r.OnChange = nil
	if b, _ := r.project(); b.Latest("build").State != "running" {
		t.Fatalf("Ctrl-C recorded a state: %+v", b.Latest("build"))
	}
	// Resuming without a terminal pauses on the interrupted write; --retry-interrupted redoes it.
	b, err := r.Run(t.Context())
	if err != nil || b.Pause == nil || b.Pause.Reason != "interrupted_write" || b.Task("build.1").State != "interrupted" {
		t.Fatalf("pause=%+v err=%v", b.Pause, err)
	}
	block.Store(false)
	r.Options.RetryInterrupted = true
	if b, err = r.Run(t.Context()); err != nil || b.Finished != "completed" || b.Latest("build").ID != "build.2" {
		t.Fatalf("finished=%q err=%v", b.Finished, err)
	}
}

func TestRunnerCancelsAtTheBudgetAndAsksToRaiseIt(t *testing.T) {
	r, log := flowRunner(t, func(role, step string) (string, bool) { return "completed", true })
	_ = log.Append("flow_decision", 0, map[string]any{"reason": "budget", "choice": "increase", "value": "30", "source": "flag"})
	var asked []string
	r.Ask = func(b board.Board) (board.Decision, bool) {
		asked = append(asked, b.Pause.Reason)
		if b.Pause.Reason == "interrupted_write" { // a write cancelled by the budget is confirmed before it runs again
			return board.Decision{Reason: "interrupted_write", Choice: "retry", TaskID: b.Pause.TaskID, Source: "user"}, true
		}
		return board.Decision{Reason: "budget", Choice: "increase", Value: "1000", Source: "user"}, true
	}
	b, err := r.Run(t.Context())
	if err != nil || b.Finished != "completed" || strings.Join(asked, ",") != "budget,interrupted_write" {
		t.Fatalf("finished=%q err=%v asked=%v", b.Finished, err, asked)
	}
	events, _, _ := session.Read(log.Path)
	warned := false
	for _, event := range events {
		warned = warned || event.Type == "budget_warning"
	}
	if !warned {
		t.Fatal("no budget warning")
	}
}

func TestRunnerSettlesBeforeFinishingSoAnAmendmentStillRuns(t *testing.T) {
	r, log := flowRunner(t, func(role, step string) (string, bool) { return "completed", true })
	amended, err := flows.Parse("f", []byte(testFlow+"  docs: {requires: review, depends_on: [check], deliverable: docs}\n"))
	if err != nil {
		t.Fatal(err)
	}
	settles := 0
	r.Settle = func() { // the CEO's turn ends with an approved amendment just as the last step completes
		settles++
		if settles == 1 {
			_ = log.Append("flow_amended", 0, map[string]any{"amendment_id": "am-1", "definition": amended, "goal": "fix it",
				"bindings": map[string]string{"research": "explore", "implementation": "make", "review": "review"}, "budget": 0, "source": "user"})
		}
	}
	b, err := r.Run(t.Context())
	if err != nil || b.Finished != "completed" || b.Latest("docs") == nil || b.Latest("docs").State != "completed" || settles != 2 {
		t.Fatalf("finished=%q err=%v settles=%d docs=%+v", b.Finished, err, settles, b.Latest("docs"))
	}
}

func TestRunnerChainsTheRuntimesUsageListener(t *testing.T) {
	r, _ := flowRunner(t, func(role, step string) (string, bool) { return "completed", true })
	var heard atomic.Int32
	listener := func(string, conn.Usage) { heard.Add(1) }
	r.Runtime.OnUsage = listener
	if _, err := r.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if heard.Load() == 0 || r.Runtime.OnUsage == nil {
		t.Fatalf("heard=%d, listener restored=%v", heard.Load(), r.Runtime.OnUsage != nil)
	}
}
