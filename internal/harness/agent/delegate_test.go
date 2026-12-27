package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

// testRuntime builds a runtime whose model answers by role: the function sees the role name and the request.
func testRuntime(t *testing.T, limits Limits, answer func(role string, request conn.Request) []conn.Event) (*Runtime, *session.Log) {
	t.Helper()
	log, err := session.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	model := fake.Func(func(ctx context.Context, request conn.Request) ([]conn.Event, error) {
		role := strings.TrimSuffix(strings.SplitN(strings.SplitN(request.Instructions, "as the ", 2)[1], " role", 2)[0], " ")
		events := answer(role, request)
		if events == nil {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return events, nil
	})
	return &Runtime{Connection: model, Log: log, Root: t.TempDir(), Roles: roles.Load("", ""), Model: func(role string) (rolemodels.Binding, error) {
		return rolemodels.Binding{Model: "model-" + role, Effort: "low"}, nil
	}, Limits: limits, Scheduler: NewScheduler(limits.MaxConcurrent)}, log
}

func delegateCall(id, role, task string) conn.Event {
	args, _ := json.Marshal(map[string]string{"role": role, "task": task})
	return conn.Event{Type: conn.ToolCallDone, CallID: id, Name: DelegateTool, Arguments: args}
}

func done(text string) []conn.Event {
	return []conn.Event{{Type: conn.TextDelta, Text: text}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 10, OutputTokens: 1}}}
}

func lastResults(request conn.Request) []conn.Item {
	var results []conn.Item
	for _, item := range request.Items {
		if item.Type == conn.ToolResult {
			results = append(results, item)
		}
	}
	return results
}

func mainAgent(r *Runtime, access string) Loop {
	role, _ := r.Roles.Find("assistant")
	return r.Prepare(Agent{ID: "main", Role: "assistant", Access: access}, role, rolemodels.Binding{Model: "main-model"})
}

func TestDelegateRunsASubagentWithOnlyItsRoleAndTask(t *testing.T) {
	var final conn.Request
	r, log := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		switch {
		case role == "explorer":
			if len(request.Items) != 1 || request.Items[0].Text != "find the total" || request.Model != "model-explorer" || request.Effort != "low" || !strings.HasPrefix(request.Instructions, "You explore a codebase") {
				t.Errorf("subagent request=%+v", request)
			}
			for _, tool := range request.Tools {
				if tool.Name == "edit_file" || tool.Name == "shell" {
					t.Errorf("explorer offered %s", tool.Name)
				}
			}
			return done("total is in cart.go:12")
		case len(request.Items) == 1:
			return []conn.Event{{Type: conn.TextDelta, Text: "secret parent context"}, delegateCall("d1", "explorer", "find the total"), {Type: conn.Final, Status: conn.Completed}}
		default:
			final = request
			return done("fixed")
		}
	})
	result, err := mainAgent(r, "write").Run(t.Context(), "fix the total")
	if err != nil || result.Text != "secret parent contextfixed" {
		t.Fatalf("%+v %v", result, err)
	}
	got := lastResults(final)
	if len(got) != 1 || got[0].IsError || !strings.Contains(got[0].Output, "status: completed") || !strings.Contains(got[0].Output, "cart.go:12") {
		t.Fatalf("delegate result=%+v", got)
	}
	total, failed, usage := r.Subagents()
	if total != 1 || failed != 0 || usage.InputTokens != 10 {
		t.Fatalf("subagents=%d/%d usage=%+v", total, failed, usage)
	}
	events, _, _ := session.Read(log.Path)
	var started map[string]any
	for _, event := range events {
		if event.Type == "subagent_started" && event.Agent == "a1" {
			_ = json.Unmarshal(event.Data, &started)
		}
	}
	if started["parent"] != "main" || started["call_id"] != "d1" || started["role"] != "explorer" || started["access"] != "read" || started["task"] != "find the total" {
		t.Fatalf("subagent_started=%v", started)
	}
}

func TestDelegateLimitsAccessToTheCallersAndReportsIt(t *testing.T) {
	var report string
	r, _ := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		if role == "assistant" && len(request.Items) > 1 && request.Items[0].Text == "fix" {
			report = lastResults(request)[0].Output
			return done("ok")
		}
		if request.Items[0].Text == "fix" {
			return []conn.Event{delegateCall("d1", "assistant", "edit it"), {Type: conn.Final, Status: conn.Completed}}
		}
		for _, tool := range request.Tools {
			if tool.Name == "edit_file" {
				t.Error("a subagent of a read caller was offered edit_file")
			}
		}
		return done("done")
	})
	if _, err := mainAgent(r, "read").Run(t.Context(), "fix"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report, "access: read (reduced from write") {
		t.Fatalf("report=%q", report)
	}
}

func TestDelegateStopsAtTheDepthLimit(t *testing.T) {
	r, _ := testRuntime(t, Limits{MaxDepth: 1, MaxConcurrent: 4, MaxSteps: 5, SubagentTimeoutS: 60}, func(string, conn.Request) []conn.Event { return done("x") })
	role, _ := r.Roles.Find("assistant")
	for _, tool := range r.Prepare(Agent{ID: "a1", Role: "assistant", Depth: 1, Access: "write"}, role, rolemodels.Binding{Model: "m"}).Tools {
		if tool.Name == DelegateTool {
			t.Fatal("delegate offered at the depth limit")
		}
	}
	if _, err := r.delegate(t.Context(), Agent{ID: "a1", Depth: 1, Access: "write"}, []byte(`{"role":"explorer","task":"x"}`)); err == nil || !strings.Contains(err.Error(), "depth limit is 1") {
		t.Fatalf("err=%v", err)
	}
	if total, _, _ := r.Subagents(); total != 0 {
		t.Fatal("an agent was created")
	}
}

func TestDelegateReportsMaxStepsTimeoutAndCutsLongResults(t *testing.T) {
	r, _ := testRuntime(t, Limits{MaxDepth: 2, MaxConcurrent: 4, MaxSteps: 1, SubagentTimeoutS: 1}, func(role string, request conn.Request) []conn.Event {
		switch request.Items[0].Text {
		case "loop":
			return []conn.Event{{Type: conn.ToolCallDone, CallID: "r", Name: "list_files", Arguments: []byte(`{"glob":"*"}`)}, {Type: conn.Final, Status: conn.Completed}}
		case "hang":
			return nil
		}
		return done(strings.Repeat("a", 6000) + strings.Repeat("z", 6000))
	})
	parent := Agent{ID: "main", Access: "write"}
	for task, status := range map[string]string{"loop": "max_steps", "hang": "timed_out"} {
		out, err := r.delegate(t.Context(), parent, []byte(`{"role":"explorer","task":"`+task+`"}`))
		if err == nil || !strings.Contains(out, "status: "+status) {
			t.Errorf("%s: out=%q err=%v", task, out, err)
		}
	}
	out, err := r.delegate(t.Context(), parent, []byte(`{"role":"explorer","task":"long"}`))
	if err != nil || len(out) > 8<<10+200 || !strings.Contains(out, "[result truncated") || !strings.HasSuffix(out, "zzz") {
		t.Fatalf("len=%d err=%v", len(out), err)
	}
}

func TestParallelDelegatesKeepCallOrderAndIsolateFailures(t *testing.T) {
	var final conn.Request
	r, _ := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		switch request.Items[0].Text {
		case "slow":
			time.Sleep(50 * time.Millisecond)
			return done("slow done")
		case "broken":
			return []conn.Event{{Type: conn.Final, Status: conn.Failed, ErrorCode: "server_error"}}
		case "go":
			if len(request.Items) == 1 {
				return []conn.Event{delegateCall("d1", "explorer", "slow"), delegateCall("d2", "explorer", "broken"), {Type: conn.Final, Status: conn.Completed}}
			}
			final = request
			return done("ok")
		}
		return done("?")
	})
	start := time.Now()
	if _, err := mainAgent(r, "write").Run(t.Context(), "go"); err != nil {
		t.Fatal(err)
	}
	results := lastResults(final)
	if len(results) != 2 || results[0].CallID != "d1" || !strings.Contains(results[0].Output, "slow done") || results[1].CallID != "d2" || !results[1].IsError || !strings.Contains(results[1].Output, "status: failed") {
		t.Fatalf("results=%+v", results)
	}
	if total, failed, _ := r.Subagents(); total != 2 || failed != 1 || time.Since(start) > 2*time.Second {
		t.Fatalf("total=%d failed=%d", total, failed)
	}
}

func TestSchedulerNeverRunsMoreAgentsThanTheLimit(t *testing.T) {
	var active, peak atomic.Int32
	r, _ := testRuntime(t, Limits{MaxDepth: 2, MaxConcurrent: 4, MaxSteps: 5, SubagentTimeoutS: 60}, func(role string, request conn.Request) []conn.Event {
		if request.Items[0].Text == "go" {
			if len(request.Items) > 1 {
				return done("all done")
			}
			events := []conn.Event{}
			for i := range 10 {
				events = append(events, delegateCall(fmt.Sprint("d", i), "explorer", fmt.Sprint("task ", i)))
			}
			return append(events, conn.Event{Type: conn.Final, Status: conn.Completed})
		}
		now := active.Add(1)
		for {
			if old := peak.Load(); now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		active.Add(-1)
		return done("found")
	})
	if _, err := mainAgent(r, "write").Run(t.Context(), "go"); err != nil {
		t.Fatal(err)
	}
	if total, _, _ := r.Subagents(); total != 10 || peak.Load() > 4 || peak.Load() < 2 {
		t.Fatalf("total=%d peak=%d", total, peak.Load())
	}
}

func TestSchedulerWaitEndsWithTheDeadline(t *testing.T) {
	s := NewScheduler(1)
	if err := s.Acquire(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := s.Acquire(ctx); err == nil {
		t.Fatal("got a second slot")
	}
}

func TestDelegationChainDoesNotDeadlock(t *testing.T) {
	r, _ := testRuntime(t, Limits{MaxDepth: 2, MaxConcurrent: 4, MaxSteps: 5, SubagentTimeoutS: 60}, func(role string, request conn.Request) []conn.Event {
		task := request.Items[0].Text
		if len(request.Items) > 1 {
			return done(task + " done")
		}
		switch {
		case task == "go":
			return []conn.Event{delegateCall("a", "assistant", "child 1"), delegateCall("b", "assistant", "child 2"), delegateCall("c", "assistant", "child 3"), {Type: conn.Final, Status: conn.Completed}}
		case strings.HasPrefix(task, "child"):
			return []conn.Event{delegateCall("x", "explorer", "grandchild"), delegateCall("y", "explorer", "grandchild"), delegateCall("z", "explorer", "grandchild"), {Type: conn.Final, Status: conn.Completed}}
		}
		return done("leaf")
	})
	finished := make(chan error, 1)
	go func() { _, err := mainAgent(r, "write").Run(t.Context(), "go"); finished <- err }()
	select {
	case err := <-finished:
		if total, failed, _ := r.Subagents(); err != nil || total != 12 || failed != 0 {
			t.Fatalf("err=%v total=%d failed=%d", err, total, failed)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("delegation chain is stuck")
	}
}

func TestCancellingTheParentCancelsSubagents(t *testing.T) {
	var started sync.WaitGroup
	started.Add(2)
	r, log := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
		if request.Items[0].Text == "go" {
			return []conn.Event{delegateCall("d1", "explorer", "wait"), delegateCall("d2", "explorer", "wait"), {Type: conn.Final, Status: conn.Completed}}
		}
		started.Done()
		return nil // blocks until cancelled
	})
	ctx, cancel := context.WithCancel(t.Context())
	go func() { started.Wait(); cancel() }()
	if _, err := mainAgent(r, "write").Run(ctx, "go"); err == nil {
		t.Fatal("cancelled turn returned no error")
	}
	events, _, _ := session.Read(log.Path)
	cancelled := 0
	for _, event := range events {
		if event.Type == "subagent_finished" && strings.Contains(string(event.Data), `"status":"cancelled"`) {
			cancelled++
		}
	}
	if cancelled != 2 {
		t.Fatalf("cancelled subagents=%d", cancelled)
	}
}

func TestApprovalAsksOnceAtATimeAndSessionApprovalStaysWithTheAgent(t *testing.T) {
	r, _ := testRuntime(t, DefaultLimits, func(string, conn.Request) []conn.Event { return done("x") })
	var asking, overlap atomic.Int32
	var asked []string
	var mu sync.Mutex
	r.Approve = func(agent Agent, tool string, _ []byte, _ string) (string, string) {
		if asking.Add(1) > 1 {
			overlap.Add(1)
		}
		time.Sleep(5 * time.Millisecond)
		asking.Add(-1)
		mu.Lock()
		asked = append(asked, agent.ID)
		mu.Unlock()
		return "approved_for_session", "user"
	}
	role, _ := r.Roles.Find("assistant")
	first := r.Prepare(Agent{ID: "a1", Role: "assistant", Depth: 1, Access: "write"}, role, rolemodels.Binding{Model: "m"})
	second := r.Prepare(Agent{ID: "a2", Role: "assistant", Depth: 1, Access: "write"}, role, rolemodels.Binding{Model: "m"})
	var wg sync.WaitGroup
	for _, loop := range []Loop{first, second, first, second} {
		wg.Add(1)
		go func() { defer wg.Done(); loop.Authorize("shell", []byte(`{}`)) }()
	}
	wg.Wait()
	if overlap.Load() != 0 || len(asked) != 2 || asked[0] == asked[1] {
		t.Fatalf("overlap=%d asked=%v", overlap.Load(), asked)
	}
}

func TestResumedSessionsContinueSubagentIDs(t *testing.T) {
	r, log := testRuntime(t, DefaultLimits, func(string, conn.Request) []conn.Event { return done("x") })
	r.SubagentsBefore = 2
	if _, err := r.delegate(t.Context(), Agent{ID: "main", Access: "write"}, []byte(`{"role":"explorer","task":"x"}`)); err != nil {
		t.Fatal(err)
	}
	events, _, _ := session.Read(log.Path)
	if events[0].Type != "subagent_started" || events[0].Agent != "a3" {
		t.Fatalf("first event=%+v", events[0])
	}
}

func TestWebHostIsAskedOncePerSession(t *testing.T) {
	asked := 0
	runtime := &Runtime{Approve: func(agent Agent, tool string, arguments []byte, cwd string) (string, string) {
		asked++
		if strings.Contains(string(arguments), "bad.example") {
			return "refused", "user"
		}
		return "approved", "user"
	}}
	ctx := context.Background()
	if err := runtime.approveHost(Agent{ID: "main"})(ctx, "docs.example"); err != nil {
		t.Fatal(err)
	}
	if err := runtime.approveHost(Agent{ID: "a1"})(ctx, "docs.example"); err != nil || asked != 1 {
		t.Fatalf("another agent was asked again: %v asked=%d", err, asked)
	}
	if err := runtime.approveHost(Agent{ID: "a1"})(ctx, "bad.example"); err == nil || !strings.Contains(err.Error(), "web-host-not-approved") {
		t.Fatal(err)
	}
}

// TestParallelSubagentsAskForAModelOnce (spec 045, T012): two subagents of one role without a model ask once; a
// cancelled choice reaches the agent that delegated as an error with the role's name.
func TestParallelSubagentsAskForAModelOnce(t *testing.T) {
	for _, choose := range []bool{true, false} {
		first := true
		var results []conn.Item
		r, _ := testRuntime(t, DefaultLimits, func(role string, request conn.Request) []conn.Event {
			if role == "explorer" {
				if request.Model != "chosen" {
					t.Errorf("model=%s", request.Model)
				}
				return done("found")
			}
			if first {
				first = false
				return []conn.Event{delegateCall("one", "explorer", "a"), delegateCall("two", "explorer", "b"), {Type: conn.Final, Status: conn.Completed}}
			}
			results = lastResults(request)
			return done("end")
		})
		var mu sync.Mutex
		saved, asked := "", 0
		r.Model = func(role string) (rolemodels.Binding, error) {
			mu.Lock()
			defer mu.Unlock()
			if saved == "" {
				return rolemodels.Binding{}, &rolemodels.NoModelError{Role: role}
			}
			return rolemodels.Binding{Model: saved}, nil
		}
		r.ChooseModels = func(_ context.Context, names []string) {
			mu.Lock()
			defer mu.Unlock()
			asked++
			if choose && slices.Equal(names, []string{"explorer"}) {
				saved = "chosen"
			}
		}
		loop := mainAgent(r, "write")
		if _, err := loop.Run(t.Context(), "go"); err != nil {
			t.Fatal(err)
		}
		if choose && asked != 1 || len(results) != 2 {
			t.Fatalf("asked %d times, results %+v", asked, results)
		}
		for _, result := range results {
			if result.IsError == choose || !choose && !strings.Contains(result.Output, "role explorer has no model") {
				t.Fatalf("result %+v", result)
			}
		}
	}
}
