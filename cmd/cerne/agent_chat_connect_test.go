package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/providers"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tui"
)

// disconnected logs ChatGPT out of a test home.
func disconnected(t *testing.T, home string) {
	t.Helper()
	if err := openai.NewStore(home).RemoveTokens("test-client"); err != nil {
		t.Fatal(err)
	}
}

// TestChatConnectsAKeyProvider (T015, T016, T017): with nothing connected the conversation starts in the menu; a
// refused key saves nothing, an accepted one leads to the roles, and the key is nowhere but in keys/.
func TestChatConnectsAKeyProvider(t *testing.T) {
	server := chatServer(t, sseReply(`{"choices":[{"delta":{"content":"hi there"}}]}`))
	home := connectTestSetup(t, server.URL)
	disconnected(t, home)
	nvidia := providerNumber(t, home, "nvidia")
	out := modelTalk(t, home, nvidia+"\nwrong-key\n\nhello\n"+nvidia+"\nwrong-key\n"+testKey+"\n"+roleNumber(t, home, "assistant")+"\n1", "--role", "assistant")
	for _, want := range []string{"No provider is connected yet.", "nvidia refused the key; nothing was saved", "Connected nvidia: 1 models.", "assistant: nvidia:nvidia/nemo · default"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}
	if strings.Count(out, "refused the key") != 2 {
		t.Fatalf("a refused key must ask again: %s", out)
	}
	if !strings.Contains(lastSession(t, home), "hi there") {
		t.Fatalf("the message typed before the connection was lost: %s", out)
	}
	if strings.Contains(out, testKey) || strings.Contains(out, "wrong-key") {
		t.Fatalf("a key was shown: %s", out)
	}
	found := false
	err := filepath.WalkDir(filepath.Join(home, ".cerne"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if bytes.Contains(data, []byte(testKey)) {
			if filepath.Base(filepath.Dir(path)) != "keys" {
				t.Errorf("the key is in %s", path)
			}
			found = true
		}
		return err
	})
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
}

func providerNumber(t *testing.T, home, name string) string {
	t.Helper()
	list, _ := providers.NewStore(home).List()
	for i, p := range list {
		if p.Name == name {
			return fmt.Sprint(i + 2) // ChatGPT is 1
		}
	}
	return fmt.Sprint(len(list) + 2) // add another
}

func roleNumber(t *testing.T, home, name string) string {
	t.Helper()
	for i, role := range agentRoleSet(home).Roles {
		if role.Name == name {
			return fmt.Sprint(i + 1)
		}
	}
	t.Fatal("no role " + name)
	return ""
}

// TestChatWithoutAConnectionStaysOpen (FR-013): cancelling does not close it; a script still stops with code 4.
func TestChatWithoutAConnectionStaysOpen(t *testing.T) {
	home := connectTestSetup(t, "unused")
	disconnected(t, home)
	out := modelTalk(t, home, "\nhello\n\n/status", "--role", "assistant")
	if strings.Count(out, "Connect a provider") != 2 || !strings.Contains(out, "The message was not sent") {
		t.Fatalf("out=%s", out)
	}
	if code, _, stderr := agentCall(home, "", "--prompt", "go", "--model", "big", "--role", "assistant"); code != 4 || strings.Contains(stderr, "Connect a provider") {
		t.Fatalf("%d %s", code, stderr)
	}
}

// TestChatAddsAProviderToTheOpenSession (FR-011): name and address are checked, and the open session can use it at
// once. A key already in the environment does not skip saving the provider.
func TestChatAddsAProviderToTheOpenSession(t *testing.T) {
	home, requests := modelsTest(t, nil)
	bindRoles(t, home, "big", "assistant")
	t.Setenv("CERNE_MEU_API_KEY", testKey)
	add := providerNumber(t, home, "")
	out := modelTalk(t, home, "one\n/connect\n"+add+"\nBad Name\nnvidia\nmeu\nhttp://example.com\nhttps://example.com/v1\n"+testKey+"\n/model meu:nemo\ntwo", "--role", "assistant")
	if !strings.Contains(out, "nvidia is already in the list") || !strings.Contains(out, "Connected meu: 1 models.") || strings.Contains(out, "Which roles") {
		t.Fatalf("out=%s", out)
	}
	if got := *requests; len(got) != 2 || got[1].Model != "nemo" || len(got[1].Items) < 3 {
		t.Fatalf("requests=%+v\n%s", got, out)
	}
	if _, ok, _ := providers.NewStore(home).Find("meu"); !ok {
		t.Fatal("the provider was not saved")
	}
}

// TestChatLoginCanBeCancelled (FR-011): the address is shown, Esc stops the wait, and a login that ends closes the
// question by itself.
func TestChatLoginCanBeCancelled(t *testing.T) {
	home := connectTestSetup(t, "unused")
	disconnected(t, home)
	old := agentLogin
	defer func() { agentLogin = old }()
	waiting := make(chan struct{})
	agentLogin = func(ctx context.Context, _ string, _ func(string) error) (openai.Credential, error) {
		fmt.Fprintln(agentLoginURLWriter, "https://login.example")
		close(waiting)
		<-ctx.Done()
		return openai.Credential{}, errors.New("stopped")
	}
	var out bytes.Buffer
	ask := func(ctx context.Context, _ string, choice tui.Choice) (string, bool) {
		if strings.HasPrefix(choice.Title, "Connect") {
			return "1", true
		}
		<-waiting
		return "", true
	}
	if chatConnect(context.Background(), home, ask, &out) || !strings.Contains(out.String(), "https://login.example") || !strings.Contains(out.String(), "Login cancelled.") {
		t.Fatalf("out=%s", out.String())
	}
	agentLogin = func(context.Context, string, func(string) error) (openai.Credential, error) {
		return openai.Credential{Subject: "someone"}, nil
	}
	out.Reset()
	ask = func(ctx context.Context, _ string, choice tui.Choice) (string, bool) {
		if strings.HasPrefix(choice.Title, "Connect") {
			return "1", true
		}
		<-ctx.Done()
		return "", false
	}
	if !chatConnect(context.Background(), home, ask, &out) || !strings.Contains(out.String(), "Connected ChatGPT account") {
		t.Fatalf("out=%s", out.String())
	}
}

// TestAProviderThatRepeatsTheKeyDoesNotShowIt (FR-012).
func TestAProviderThatRepeatsTheKeyDoesNotShowIt(t *testing.T) {
	err := withoutKey(&conn.Error{Category: conn.BadRequest, Cause: errors.New("bad key " + testKey)}, testKey)
	if strings.Contains(connectFailure("x", err), testKey) || !conn.IsCategory(err, conn.BadRequest) {
		t.Fatal(err)
	}
}

// TestAModelRecommendsForTheRoles (T018, FR-015, FR-016): one request with names, descriptions and models only; what
// does not exist is dropped; nothing is saved before the person accepts.
func TestAModelRecommendsForTheRoles(t *testing.T) {
	reply := ""
	home, requests := modelsTest(t, func(conn.Request) []conn.Event {
		return []conn.Event{{Type: conn.TextDelta, Text: reply}, {Type: conn.Final, Status: conn.Completed, Usage: conn.Usage{InputTokens: 50, OutputTokens: 9}}}
	})
	accept := "" // the answer to the last question
	var titles, labels []string
	talk := func() string {
		var out bytes.Buffer
		ask := func(ctx context.Context, _ string, choice tui.Choice) (string, bool) {
			titles = append(titles, choice.Title)
			switch {
			case strings.HasPrefix(choice.Title, "Which roles"):
				return choice.Options[len(choice.Options)-1].Key, true
			case strings.HasPrefix(choice.Title, "Which model"):
				return "tiny", true
			case strings.HasPrefix(choice.Title, "Asking"):
				<-ctx.Done()
				return "", false
			}
			labels = nil
			for _, option := range choice.Options {
				labels = append(labels, option.Label)
			}
			return accept, true
		}
		chatAgents(context.Background(), home, nil, &agentOptions{role: "ceo"}, ask, io.Writer(&out))
		return out.String()
	}
	reply = "I would pick big."
	if out := talk(); !strings.Contains(out, "gave no recommendation Cerne can read") || len(savedModels(t, home)) != 0 {
		t.Fatalf("out=%s", out)
	}
	if got := (*requests)[0]; len(*requests) != 1 || got.Model != "tiny" || len(got.Tools) != 0 || len(got.Items) != 1 || !strings.Contains(got.Items[0].Text, `"nvidia:nemo"`) || strings.Contains(got.Items[0].Text, home) {
		t.Fatalf("requests=%+v", *requests)
	}
	reply = "```json\n" + `{"recommendations":[
		{"role":"ceo","model":"big","effort":"high","reason":"plans\u001b[2J"},
		{"role":"ceo","model":"tiny","effort":"low"},
		{"role":"explorer","model":"nvidia:nemo"},
		{"role":"nobody","model":"big","effort":"high"},
		{"role":"planner","model":"gone","effort":"high"},
		{"role":"reviewer","model":"mid","effort":"high"},
		{"role":"assistant","model":"big","effort":"huge"}]}` + "\n```"
	if out := talk(); len(savedModels(t, home)) != 0 || !strings.Contains(out, "50 input and 9 output tokens") {
		t.Fatalf("saved without an answer: %s", out)
	}
	if len(labels) != 3 || strings.Contains(labels[0], "\x1b") {
		t.Fatalf("labels=%q", labels)
	}
	accept = "2"
	talk()
	if saved := savedModels(t, home); len(saved) != 1 || saved["explorer"].String() != "nvidia:nemo · default" {
		t.Fatalf("saved=%v", saved)
	}
	accept = "3"
	talk()
	if saved := savedModels(t, home); len(saved) != 2 || saved["ceo"].String() != "big · high" {
		t.Fatalf("saved=%v", saved)
	}
}
