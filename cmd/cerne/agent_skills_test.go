package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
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
	if err := os.WriteFile(filepath.Join(home, ".cerne", "agent", "default-model"), []byte("fake-model"), 0o600); err != nil {
		t.Fatal(err)
	}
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
		Model: func(string) string { return "m" }, Limits: harnessagent.DefaultLimits, Scheduler: harnessagent.NewScheduler(4)}
	state := &ceoState{runtime: runtime, log: func() *session.Log { return log }}
	var out bytes.Buffer
	say := state.talk(context.Background(), newFlowConsole(&out, false))
	say("$demo")
	say("how is it going?")
	if len(sent) != 1 || !strings.Contains(sent[0], "demo body") || !strings.Contains(sent[0], "how is it going?") {
		t.Fatalf("sent %q out %s", sent, out.String())
	}
}
