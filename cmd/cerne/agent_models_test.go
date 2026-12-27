package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/providers"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

// bindRoles gives roles a model, as the person does in /agents.
func bindRoles(t *testing.T, home, model string, names ...string) {
	t.Helper()
	if err := rolemodels.Set(rolemodels.Path(home), names, rolemodels.Binding{Model: model, Effort: rolemodels.DefaultEffort}); err != nil {
		t.Fatal(err)
	}
}

// modelsTest is a home with ChatGPT (big and tiny take effort, mid does not) and NVIDIA (nemo), recording the requests.
func modelsTest(t *testing.T, answer func(conn.Request) []conn.Event) (home string, requests *[]conn.Request) {
	t.Helper()
	home = promptTestSetup(t, nil)
	requests = &[]conn.Request{}
	efforts := []string{"low", "medium", "high"}
	stream := fake.Func(func(_ context.Context, r conn.Request) ([]conn.Event, error) {
		*requests = append(*requests, r)
		if answer != nil {
			if events := answer(r); events != nil {
				return events, nil
			}
		}
		return []conn.Event{{Type: conn.TextDelta, Text: "ok"}, {Type: conn.Final, Status: conn.Completed}}, nil
	})
	agentConnection = func(string) conn.Connection {
		return listing{stream, []conn.Model{{Slug: "big", Efforts: efforts}, {Slug: "tiny", Efforts: efforts}, {Slug: "mid"}}}
	}
	old := agentProviderConnection
	t.Cleanup(func() { agentProviderConnection = old })
	agentProviderConnection = func(providers.Provider, string) (conn.Connection, error) {
		return listing{stream, []conn.Model{{Slug: "nemo"}}}, nil
	}
	if err := providers.NewStore(home).SaveKey("nvidia", "k"); err != nil {
		t.Fatal(err)
	}
	agentContext = func(_ context.Context, cwd, _ string) (wsctx.Result, error) {
		return wsctx.Result{Mode: "generic", CWD: cwd}, nil
	}
	useAgentCWD(t, t.TempDir())
	return home, requests
}

type listing struct {
	conn.Connection
	models []conn.Model
}

func (l listing) Models(context.Context) ([]conn.Model, error) { return l.models, nil }

// modelTalk types input in the line-by-line conversation.
func modelTalk(t *testing.T, home, input string, args ...string) string {
	t.Helper()
	oldInput, oldTerminal := setupInput, setupInputIsTerminal
	defer func() { setupInput, setupInputIsTerminal = oldInput, oldTerminal }()
	setupInputIsTerminal = func() bool { return true }
	setupInput = func() io.Reader { return strings.NewReader(input + "\n/exit\n") }
	var stdout, stderr bytes.Buffer
	if status := runAgent(args, &stdout, &stderr, localizer{}, home); status != 0 {
		t.Fatalf("code=%d stderr=%s", status, stderr.String())
	}
	return stderr.String()
}

func savedModels(t *testing.T, home string) map[string]rolemodels.Binding {
	t.Helper()
	saved, err := rolemodels.Load(rolemodels.Path(home))
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func delegateTo(role string) []conn.Event {
	arguments, _ := json.Marshal(map[string]string{"role": role, "task": "look"})
	return []conn.Event{{Type: conn.ToolCallDone, CallID: "d1", Name: "delegate", Arguments: arguments}, {Type: conn.Final, Status: conn.Completed}}
}

// TestAgentModelsSetsARole (T008): --set needs --role; only listed models and efforts the model takes are accepted.
func TestAgentModelsSetsARole(t *testing.T) {
	home, _ := modelsTest(t, nil)
	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := runAgent(args, &stdout, &stderr, localizer{}, home)
		return code, stdout.String(), stderr.String()
	}
	for want, commands := range map[int][]string{
		2: {"--set big", "--role ceo", "--effort high", "--set big --role ceo --effort huge", "--set mid --role ceo --effort high", "--set big --class small"},
		3: {"--set gone --role ceo", "--set big --role nobody"},
	} {
		for _, command := range commands {
			if code, _, stderr := run(append([]string{"models"}, strings.Fields(command)...)...); code != want {
				t.Errorf("%s: code=%d stderr=%s", command, code, stderr)
			}
		}
	}
	if len(savedModels(t, home)) != 0 {
		t.Fatal("a refused command saved something")
	}
	if code, stdout, _ := run("models", "--set", "nvidia:nemo", "--role", "ceo"); code != 0 || stdout != "ceo: nvidia:nemo · default\n" {
		t.Fatalf("%d %s", code, stdout)
	}
	if _, _, stderr := run("models", "--set", "big", "--role", "assistant"); !strings.Contains(stderr, "Recommended effort for assistant, which can write files: high") {
		t.Fatalf("no recommendation: %s", stderr)
	}
	if got := savedModels(t, home)["assistant"]; got.Effort != "default" {
		t.Fatalf("saved %v", got)
	}
	if _, _, stderr := run("models", "--set", "big", "--role", "explorer", "--effort", "low"); stderr != "" {
		t.Fatalf("stderr=%s", stderr)
	}
	if _, text, _ := run("models"); !strings.Contains(text, "chatgpt · 3 models\n  big  assistant, explorer\n") || !strings.Contains(text, "nvidia · 1 models\n  nvidia:nemo  ceo\n") {
		t.Fatalf("text=%s", text)
	}
	_, stdout, _ := run("roles", "--json")
	var listed struct {
		Roles []struct{ Name, Model, Effort string }
	}
	if err := json.Unmarshal([]byte(stdout), &listed); err != nil {
		t.Fatal(err)
	}
	for _, role := range listed.Roles {
		if role.Name == "explorer" && (role.Model != "big" || role.Effort != "low") || role.Name == "planner" && role.Model != "" {
			t.Fatalf("%+v", role)
		}
	}
	if _, text, _ := run("roles"); !strings.Contains(text, "no model") {
		t.Fatalf("text=%s", text)
	}
}

// TestAgentRolesUseTheirOwnModels (US1): each agent runs, and is logged, with its role's model and effort, also in
// different providers.
func TestAgentRolesUseTheirOwnModels(t *testing.T) {
	calls := 0
	home, requests := modelsTest(t, func(conn.Request) []conn.Event {
		if calls++; calls == 1 {
			return delegateTo("explorer")
		}
		return nil
	})
	if err := rolemodels.Set(rolemodels.Path(home), []string{"reviewer"}, rolemodels.Binding{Model: "big", Effort: "high"}); err != nil {
		t.Fatal(err)
	}
	bindRoles(t, home, "nvidia:nemo", "explorer")
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "go", "--role", "reviewer"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if got := *requests; len(got) != 3 || got[0].Model != "big" || got[0].Effort != "high" || got[1].Model != "nemo" || got[1].Effort != "" || got[2].Model != "big" {
		t.Fatalf("requests=%+v", got)
	}
	log := lastSession(t, home)
	if !strings.Contains(log, `"effort":"high"`) || !strings.Contains(log, `"model":"nvidia:nemo"`) {
		t.Fatalf("log=%s", log)
	}
}

func lastSession(t *testing.T, home string) string {
	t.Helper()
	dir := filepath.Join(home, ".cerne", "agent", "sessions")
	sessions, err := session.List(dir)
	if err != nil || len(sessions) == 0 {
		t.Fatalf("sessions=%v err=%v", sessions, err)
	}
	log, _ := os.ReadFile(filepath.Join(dir, sessions[0].ID+".jsonl"))
	return string(log)
}

// TestARoleWithoutAModelDoesNotRun (US2, T009): scripts stop with code 2, the role and the command, before any request.
func TestARoleWithoutAModelDoesNotRun(t *testing.T) {
	home, requests := modelsTest(t, nil)
	run := func(args ...string) (int, string) {
		var stdout, stderr bytes.Buffer
		return runAgent(args, &stdout, &stderr, localizer{}, home), stderr.String()
	}
	check := func(role string, args ...string) {
		t.Helper()
		code, stderr := run(args...)
		if code != 2 || !strings.Contains(stderr, "agent-role-without-model") || !strings.Contains(stderr, "role "+role+" has no model") || !strings.Contains(stderr, "cerne agent models --set SLUG --role ") {
			t.Fatalf("%v: code=%d stderr=%s", args, code, stderr)
		}
	}
	check("ceo", "--prompt", "go")
	check("explorer", "--prompt", "go", "--team", "explore")
	bindRoles(t, home, "big", "explorer", "planner", "assistant")
	check("reviewer", "--prompt", "go", "--flow", "generic")
	bindRoles(t, home, "retired", "ceo")
	check("ceo", "--prompt", "go")
	bindRoles(t, home, "anthropic:claude-x", "ceo")
	if _, stderr := run("--prompt", "go"); !strings.Contains(stderr, "needs anthropic, which is not connected") {
		t.Fatalf("stderr=%s", stderr)
	}
	if len(*requests) != 0 {
		t.Fatalf("a model was called: %+v", *requests)
	}
	if sessions, _ := session.List(filepath.Join(home, ".cerne", "agent", "sessions")); len(sessions) != 0 {
		t.Fatalf("sessions left behind: %v", sessions)
	}
}

// TestSessionModelServesTheMainRoleAndTheOnesWithoutAModel (FR-009, FR-010, FR-019), also after a resume.
func TestSessionModelServesTheMainRoleAndTheOnesWithoutAModel(t *testing.T) {
	next := ""
	home, requests := modelsTest(t, func(r conn.Request) []conn.Event {
		if role := next; role != "" {
			next = ""
			return delegateTo(role)
		}
		return nil
	})
	bindRoles(t, home, "mid", "reviewer", "explorer")
	run := func(args ...string) string {
		t.Helper()
		*requests = nil
		var stdout, stderr bytes.Buffer
		if code := runAgent(append(args, "--prompt", "go", "--json"), &stdout, &stderr, localizer{}, home); code != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		var result struct {
			ID string `json:"session_id"`
		}
		_ = json.Unmarshal(stdout.Bytes(), &result)
		return result.ID
	}
	next = "explorer"
	id := run("--role", "reviewer", "--model", "big", "--effort", "high")
	if got := *requests; got[0].Model != "big" || got[0].Effort != "high" || got[1].Model != "mid" {
		t.Fatalf("%+v", got)
	}
	next = "planner"
	run("--resume", id)
	if got := *requests; got[0].Model != "big" || got[0].Effort != "high" || got[1].Model != "big" || got[1].Effort != "high" {
		t.Fatalf("%+v", got)
	}
	for _, args := range [][]string{{"--effort", "high"}, {"--model", "big", "--effort", "huge"}, {"--model", "mid", "--effort", "high"}} {
		var stderr bytes.Buffer
		if code := runAgent(append(args, "--prompt", "go"), io.Discard, &stderr, localizer{}, home); code != 2 {
			t.Errorf("%v: code=%d stderr=%s", args, code, stderr.String())
		}
	}
	if len(savedModels(t, home)) != 2 {
		t.Fatal("--model changed the saved models")
	}
}

// TestChatAgentsChoosesModels (T011): several roles at once, the recommendation, and cancelling at each question.
func TestChatAgentsChoosesModels(t *testing.T) {
	home, _ := modelsTest(t, nil)
	out := modelTalk(t, home, "/agents\n\n/agents\n1\n\n/agents\n1\n1\n\n")
	if len(savedModels(t, home)) != 0 || strings.Count(out, "Nothing changed.") != 3 {
		t.Fatalf("cancelled, but saved: %s", out)
	}
	order := map[string]string{}
	for i, role := range agentRoleSet(home).Roles {
		order[role.Name] = string(rune('1' + i))
	}
	out = modelTalk(t, home, "/agents\n"+order["ceo"]+", "+order["assistant"]+"\n99\nbig\n1")
	saved := savedModels(t, home)
	if saved["ceo"] != (rolemodels.Binding{Model: "big", Effort: "default"}) || saved["assistant"] != saved["ceo"] || len(saved) != 2 {
		t.Fatalf("saved=%v\n%s", saved, out)
	}
	for _, want := range []string{"no model", "chatgpt\n", "nvidia\n", "high (recommended for roles that write files", "Recommended effort for assistant, which can write files: high"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}
	out = modelTalk(t, home, "/agents\n"+order["ceo"]+"\nnvidia:nemo")
	if savedModels(t, home)["ceo"].Model != "nvidia:nemo" || strings.Contains(out, "Effort of") {
		t.Fatalf("a model without effort was asked for one: %s", out)
	}
}

// TestChatAsksForAMissingModel (T012): the message goes on without being typed again; cancelling keeps the
// conversation and tells the agent that delegated; /agents changes the open conversation.
func TestChatAsksForAMissingModel(t *testing.T) {
	delegate := true
	home, requests := modelsTest(t, func(r conn.Request) []conn.Event {
		if delegate {
			delegate = false
			return delegateTo("explorer")
		}
		return nil
	})
	out := modelTalk(t, home, "hello\n\nhello\nbig\n4\n\n", "--role", "reviewer")
	if !strings.Contains(out, "The message was not sent.") {
		t.Fatalf("out=%s", out)
	}
	got := *requests
	if len(got) != 2 || got[0].Model != "big" || got[0].Effort != "high" || got[0].Items[0].Text != "hello" {
		t.Fatalf("requests=%+v\n%s", got, out)
	}
	if last := got[1].Items[len(got[1].Items)-1]; !last.IsError || !strings.Contains(last.Output, "role explorer has no model") {
		t.Fatalf("the delegation got %+v", last)
	}
	*requests, delegate = nil, true
	modelTalk(t, home, "hello\nnvidia:nemo", "--role", "reviewer")
	if got := *requests; len(got) != 3 || got[1].Model != "nemo" || savedModels(t, home)["explorer"].Model != "nvidia:nemo" {
		t.Fatalf("requests=%+v", got)
	}
	*requests = nil
	number := ""
	for i, role := range agentRoleSet(home).Roles {
		if role.Name == "reviewer" {
			number = string(rune('1' + i))
		}
	}
	modelTalk(t, home, "hello\n/agents\n"+number+"\ntiny\n2\nagain", "--role", "reviewer")
	if got := *requests; len(got) != 2 || got[1].Model != "tiny" || got[1].Effort != "low" {
		t.Fatalf("requests=%+v", got)
	}
}

// TestChatModelKeepsTheEffortWhenItCan (T007): and it is for this session only.
func TestChatModelKeepsTheEffortWhenItCan(t *testing.T) {
	home, requests := modelsTest(t, nil)
	if err := rolemodels.Set(rolemodels.Path(home), []string{"assistant"}, rolemodels.Binding{Model: "big", Effort: "high"}); err != nil {
		t.Fatal(err)
	}
	out := modelTalk(t, home, "/model tiny\none\n/model mid\ntwo\n/new\nthree", "--role", "assistant")
	got := *requests
	if len(got) != 3 || got[0].Model != "tiny" || got[0].Effort != "high" || got[1].Model != "mid" || got[1].Effort != "" || got[2].Model != "big" || !strings.Contains(out, "mid is not known to take effort high") {
		t.Fatalf("requests=%+v\n%s", got, out)
	}
	if saved := savedModels(t, home); saved["assistant"].Model != "big" {
		t.Fatalf("saved=%v", saved)
	}
}

// TestAProposalWithARoleWithoutAModelStaysPending (T009): approving asks for the models first, and nothing is lost.
func TestAProposalWithARoleWithoutAModelStaysPending(t *testing.T) {
	home := promptTestSetup(t, []fake.Step{
		proposeStep(`{"mode":"team","team":"explore","goal":"map the code","criteria":["lists packages"],"reason":"enough"}`),
		deliverStep("packages listed"),
	})
	useAgentCWD(t, t.TempDir())
	bindRoles(t, home, "m", "ceo")
	code, _, stderr := ceoRun(t, home, "--prompt", "map the code")
	if code != 2 || !strings.Contains(stderr, "role explorer has no model") {
		t.Fatalf("%d %s", code, stderr)
	}
	sessions, _ := session.List(filepath.Join(home, ".cerne", "agent", "sessions"))
	bindRoles(t, home, "m", "explorer")
	if code, stdout, stderr := ceoRun(t, home, "--resume", sessions[0].ID, "--approve-plan"); code != 0 || !strings.Contains(stdout, "packages listed") {
		t.Fatalf("%d %s %s", code, stdout, stderr)
	}
}

// TestAFailedModelKeepsTheConversationOpen: a listed model the account cannot use fails; the person changes it and goes on.
func TestAFailedModelKeepsTheConversationOpen(t *testing.T) {
	home, requests := modelsTest(t, nil)
	working := agentProviderConnection
	agentProviderConnection = func(p providers.Provider, key string) (conn.Connection, error) {
		return listing{fake.Func(func(context.Context, conn.Request) ([]conn.Event, error) {
			return nil, &conn.Error{Category: conn.BadRequest, Code: "not-for-this-account"}
		}), []conn.Model{{Slug: "nemo"}}}, nil
	}
	defer func() { agentProviderConnection = working }()
	bindRoles(t, home, "nvidia:nemo", "assistant")
	out := modelTalk(t, home, "one\n/model big\ntwo", "--role", "assistant")
	if !strings.Contains(out, "not-for-this-account") || !strings.Contains(out, "The conversation is still open") {
		t.Fatalf("out=%s", out)
	}
	if got := *requests; len(got) != 1 || got[0].Model != "big" {
		t.Fatalf("requests=%+v", got)
	}
}

// TestChatAgentsTakesAModelAway (FR-003): only roles that have one offer it; the open conversation goes on, and the
// next one asks.
func TestChatAgentsTakesAModelAway(t *testing.T) {
	home, requests := modelsTest(t, nil)
	reviewer, explorer := roleNumber(t, home, "reviewer"), roleNumber(t, home, "explorer")
	if out := modelTalk(t, home, "/agents\n"+explorer+"\n"); strings.Contains(out, noModelOption) {
		t.Fatalf("offered to a role without a model: %s", out)
	}
	bindRoles(t, home, "big", "reviewer", "explorer", "ceo")
	out := modelTalk(t, home, "one\n/agents\n"+reviewer+","+explorer+"\n"+noModelOption+"\ntwo\n/new\nthree\n", "--role", "reviewer")
	if saved := savedModels(t, home); len(saved) != 1 || saved["ceo"].Model != "big" {
		t.Fatalf("saved=%v\n%s", saved, out)
	}
	if got := *requests; len(got) != 2 || got[1].Model != "big" || !strings.Contains(out, "This conversation goes on with big") || !strings.Contains(out, "role reviewer has no model") {
		t.Fatalf("requests=%+v\n%s", got, out)
	}
}
