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

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

// skillTest gives a home with the skills and a fake model that records what it receives and answers "ok".
func skillTest(t *testing.T, names ...string) (home string, requests *[]conn.Request, talk func(input string, args ...string) string) {
	t.Helper()
	home = promptTestSetup(t, nil)
	requests = &[]conn.Request{}
	model := fake.Func(func(_ context.Context, r conn.Request) ([]conn.Event, error) {
		*requests = append(*requests, r)
		return []conn.Event{{Type: conn.TextDelta, Text: "ok"}, {Type: conn.Final, Status: conn.Completed}}, nil
	})
	agentConnection = func(string) conn.Connection { return model }
	bindRoles(t, home, "fake-model", "assistant", "ceo")
	for _, name := range names {
		writeTestSkill(t, home, name, name+" body")
	}
	oldInput, oldTerminal := setupInput, setupInputIsTerminal
	t.Cleanup(func() { setupInput, setupInputIsTerminal = oldInput, oldTerminal })
	setupInputIsTerminal = func() bool { return true }
	talk = func(input string, args ...string) string {
		t.Helper()
		setupInput = func() io.Reader { return strings.NewReader(input + "\n/exit\n") }
		var stdout, stderr bytes.Buffer
		if status := runAgent(args, &stdout, &stderr, localizer{}, home); status != 0 {
			t.Fatalf("code=%d stderr=%s", status, stderr.String())
		}
		return stderr.String()
	}
	return home, requests, talk
}

func writeTestSkill(t *testing.T, home, name, body string) {
	t.Helper()
	dir := filepath.Join(home, ".agents", "skills", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\ndescription: About "+name+".\n---\n"+body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func lastText(request conn.Request) string { return request.Items[len(request.Items)-1].Text }

// TestAgentSkillGoesWithTheMessage (spec 044, FR-001, FR-005): content and text in one message, also after --resume
// without the file.
func TestAgentSkillGoesWithTheMessage(t *testing.T) {
	home, requests, talk := skillTest(t, "demo")
	talk("$demo olá\nnext", "--role", "assistant")
	if len(*requests) != 2 {
		t.Fatalf("requests=%d", len(*requests))
	}
	sent := lastText((*requests)[0])
	if !strings.HasPrefix(sent, `<skill name="demo">`) || !strings.Contains(sent, "demo body") || !strings.HasSuffix(sent, "</skill>\n\nolá") {
		t.Fatalf("sent %q", sent)
	}
	if lastText((*requests)[1]) != "next" {
		t.Fatalf("the skill went twice: %q", lastText((*requests)[1]))
	}
	if err := os.RemoveAll(filepath.Join(home, ".agents")); err != nil {
		t.Fatal(err)
	}
	sessions, _ := session.List(filepath.Join(home, ".cerne", "agent", "sessions"))
	if sessions[0].FirstMessage != "$demo olá" {
		t.Fatalf("title %q", sessions[0].FirstMessage)
	}
	talk("again", "--resume", sessions[0].ID)
	if got := (*requests)[2].Items[0].Text; got != sent {
		t.Fatalf("resumed %q, sent %q", got, sent)
	}
}

// TestAgentSkillAloneWaitsForTheNextMessage (FR-002): a typo or a command in between does not spend it.
func TestAgentSkillAloneWaitsForTheNextMessage(t *testing.T) {
	_, requests, talk := skillTest(t, "demo", "other")
	out := talk("$demo\n$other\n$nothing at all\n/status\n$50 is a lot", "--role", "assistant")
	for _, want := range []string{"Skill demo goes with your next message.", "Skill other replaces demo", "unknown skill $nothing;"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}
	if len(*requests) != 1 || !strings.Contains(lastText((*requests)[0]), "other body") || strings.Contains(lastText((*requests)[0]), "demo body") {
		t.Fatalf("requests %+v", *requests)
	}
}

// TestAgentSkillHelpAndRefusals (FR-003, FR-006): /help stays the command and $help is the skill, a refused skill sends nothing.
func TestAgentSkillHelpAndRefusals(t *testing.T) {
	home, requests, talk := skillTest(t, "demo", "help")
	writeTestSkill(t, home, "big", strings.Repeat("x", 256<<10))
	out := talk("/help\n$big text\n$help", "--role", "assistant")
	for _, want := range []string{"List the commands and the shortcuts", "$demo     About demo.", "Skill help goes with your next message.", "error: skill big is larger than 256 KiB"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}
	if len(*requests) != 0 {
		t.Fatalf("requests %+v", *requests)
	}
}

// TestAgentPromptTakesASkill (FR-007).
func TestAgentPromptTakesASkill(t *testing.T) {
	home, requests, _ := skillTest(t, "demo")
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "$demo olá", "--role", "assistant"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if sent := lastText((*requests)[0]); !strings.Contains(sent, "demo body") || !strings.HasSuffix(sent, "\n\nolá") {
		t.Fatalf("sent %q", sent)
	}
}

// TestCEOTalkTakesASkillDuringAFlow: the message beside a flow carries the skill as any other.
func TestCEOTalkTakesASkillDuringAFlow(t *testing.T) {
	home := t.TempDir()
	writeTestSkill(t, home, "demo", "demo body")
	log, err := session.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	var sent []string
	model := fake.Func(func(_ context.Context, r conn.Request) ([]conn.Event, error) {
		sent = append(sent, lastText(r))
		return []conn.Event{{Type: conn.TextDelta, Text: "fine"}, {Type: conn.Final, Status: conn.Completed}}, nil
	})
	runtime := &harnessagent.Runtime{Connection: model, Log: log, Root: t.TempDir(), Home: home, Roles: roles.Load("", ""),
		Model: func(string) (rolemodels.Binding, error) { return rolemodels.Binding{Model: "m"}, nil }, Limits: harnessagent.DefaultLimits, Scheduler: harnessagent.NewScheduler(4)}
	state := &ceoState{runtime: runtime, log: func() *session.Log { return log }}
	var out bytes.Buffer
	say := state.talk(context.Background(), newFlowConsole(&out, false))
	say("$demo")
	say("how is it going?")
	if len(sent) != 1 || !strings.Contains(sent[0], "demo body") || !strings.Contains(sent[0], "how is it going?") {
		t.Fatalf("sent %q out %s", sent, out.String())
	}
}

// TestAgentBuiltinSkill (spec 046, SC-002): $ponytail works with no skill installed.
func TestAgentBuiltinSkill(t *testing.T) {
	_, requests, talk := skillTest(t)
	out := talk("/help\n$ponytail olá", "--role", "assistant")
	if !strings.Contains(out, "$ponytail Lazy senior dev mode") {
		t.Fatalf("not in /help: %s", out)
	}
	if sent := lastText((*requests)[0]); !strings.Contains(sent, "You are a lazy senior developer") || !strings.HasSuffix(sent, "\n\nolá") {
		t.Fatalf("sent %q", sent)
	}
	if strings.Contains((*requests)[0].Instructions, "Always-active") || strings.Contains(out, "Always-active") {
		t.Fatal("active without anyone asking")
	}
}

func skillsCommand(t *testing.T, home string, want int, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errs bytes.Buffer
	if code := runAgent(append([]string{"skills"}, args...), &out, &errs, localizer{}, home); code != want {
		t.Fatalf("%v: code=%d want %d stderr=%s", args, code, want, errs.String())
	}
	return out.String(), errs.String()
}

// TestAgentSkillsCommand (FR-003, FR-004).
func TestAgentSkillsCommand(t *testing.T) {
	home, _, _ := skillTest(t, "demo")
	table, _ := skillsCommand(t, home, 0)
	for _, want := range []string{"demo      user     ", "ponytail  builtin  3.5 KB  no", "Built in: ponytail 5.4.0 by DietrichGebert, MIT license"} {
		if !strings.Contains(table, want) {
			t.Fatalf("missing %q in %s", want, table)
		}
	}
	if out, _ := skillsCommand(t, home, 0, "--always", "ponytail"); !strings.Contains(out, "from the next session") {
		t.Fatal(out)
	}
	data, _ := skillsCommand(t, home, 0, "--json")
	var result struct {
		Skills []struct {
			Name, Origin, Author, License string
			Always                        bool
		}
		Warnings []string
	}
	if err := json.Unmarshal([]byte(data), &result); err != nil || len(result.Skills) != 2 || result.Skills[0].Always || !result.Skills[1].Always || result.Skills[1].License != "MIT" || result.Warnings == nil {
		t.Fatalf("%v %s", err, data)
	}
	skillsCommand(t, home, 3, "--always", "nothing")
	skillsCommand(t, home, 2, "--always")
	skillsCommand(t, home, 2, "--always", "demo", "--never", "ponytail")
	skillsCommand(t, home, 2, "--other")
}

// TestAgentAlwaysActiveSkill (FR-006 to FR-009): in the instructions of the assistant, not sent again by $NAME, and
// kept on --resume after the person turns it off.
func TestAgentAlwaysActiveSkill(t *testing.T) {
	home, requests, talk := skillTest(t, "demo")
	skillsCommand(t, home, 0, "--always", "demo")
	out := talk("$demo\n$demo olá\n$demo again\n/status", "--role", "assistant")
	if strings.Count(out, "Skill demo is already active in this conversation.") != 3 || strings.Count(out, "Always-active skills for agents that write: demo (user, 0.0 KB)") != 2 {
		t.Fatal(out)
	}
	if len(*requests) != 2 || lastText((*requests)[0]) != "olá" || lastText((*requests)[1]) != "again" {
		t.Fatalf("requests %+v", *requests)
	}
	first := (*requests)[0].Instructions
	if strings.Count(first, "demo body") != 1 {
		t.Fatalf("instructions %q", first)
	}

	skillsCommand(t, home, 0, "--never", "demo")
	writeTestSkill(t, home, "demo", "newer text")
	sessions, _ := session.List(filepath.Join(home, ".cerne", "agent", "sessions"))
	out = talk("$demo more\n/status", "--resume", sessions[0].ID)
	if got := (*requests)[2]; got.Instructions != first || lastText(got) != "more" {
		t.Fatalf("resumed with %q, text %q", got.Instructions, lastText(got))
	}
	if !strings.Contains(out, "in this conversation, from when it started: demo") {
		t.Fatal(out)
	}
	talk("fresh", "--role", "assistant")
	if got := (*requests)[3].Instructions; strings.Contains(got, "demo body") || strings.Contains(got, "newer text") {
		t.Fatalf("still active: %q", got)
	}
}

// TestAgentAlwaysActiveSkillLeavesReadersAlone: the CEO does not get it, so $NAME sends it as usual; a skill that is
// gone only warns; --json stays clean.
func TestAgentAlwaysActiveSkillLeavesReadersAlone(t *testing.T) {
	home, requests, talk := skillTest(t, "demo")
	skillsCommand(t, home, 0, "--always", "demo")
	talk("$demo olá")
	if got := (*requests)[0]; strings.Contains(got.Instructions, "demo body") || !strings.Contains(lastText(got), "demo body") {
		t.Fatalf("CEO got %q, text %q", got.Instructions, lastText(got))
	}
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"--prompt", "oi", "--role", "assistant", "--json"}, &stdout, &stderr, localizer{}, home); code != 0 || strings.Contains(stderr.String(), "Always-active") {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if code := runAgent([]string{"--prompt", "$demo", "--role", "assistant"}, &stdout, &stderr, localizer{}, home); code != 2 {
		t.Fatalf("nothing to send: code=%d stderr=%s", code, stderr.String())
	}
	if err := os.RemoveAll(filepath.Join(home, ".agents")); err != nil {
		t.Fatal(err)
	}
	if out := talk("oi", "--role", "assistant"); !strings.Contains(out, "warning: always-active skill left out: skill demo not found") {
		t.Fatal(out)
	}
}
