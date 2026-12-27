package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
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
	from := "1"  // all providers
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
			case strings.HasPrefix(choice.Title, "Recommend models"):
				return from, true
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
	accept, from, *requests = "", "nvidia", nil
	talk()
	if sent := (*requests)[0].Items[0].Text; strings.Contains(sent, `"big"`) || !strings.Contains(sent, `"nvidia:nemo"`) || len(labels) != 2 || !strings.HasPrefix(labels[0], "explorer") {
		t.Fatalf("only nvidia: sent=%s labels=%q", sent, labels)
	}
	from, *requests = "", nil
	if out := talk(); len(*requests) != 0 || !strings.Contains(out, "Nothing changed.") {
		t.Fatalf("cancelled, but asked: %s", out)
	}
}

// TestChatRemovesAConnection (T022, FR-020): it names the roles that stop, keeps by default, leaves their models saved,
// and the open conversation says that it needs another model.
func TestChatRemovesAConnection(t *testing.T) {
	home, requests := modelsTest(t, nil)
	bindRoles(t, home, "nvidia:nemo", "assistant", "explorer")
	nvidia := providerNumber(t, home, "nvidia")
	keys := providers.NewStore(home)
	saved := func() bool { p, _, _ := keys.Find("nvidia"); return keys.Connected(p) }
	out := modelTalk(t, home, "/connect\n"+nvidia+"\n\n/connect\n"+nvidia+"\n2\n\n/connect\n"+nvidia+"\n2\n1", "--role", "assistant")
	if !saved() || !strings.Contains(out, "choose another model: assistant, explorer") {
		t.Fatalf("removed without a yes: %s", out)
	}
	out = modelTalk(t, home, "one\n/connect\n"+nvidia+"\n2\n2\n/model big\ntwo", "--role", "assistant")
	if saved() || !strings.Contains(out, "Removed nvidia.") || !strings.Contains(out, "This conversation uses nvidia:nemo, which is no longer connected") {
		t.Fatalf("out=%s", out)
	}
	if got := *requests; len(got) != 2 || got[1].Model != "big" || savedModels(t, home)["explorer"].Model != "nvidia:nemo" {
		t.Fatalf("requests=%+v", got)
	}
	t.Setenv("NVIDIA_API_KEY", testKey)
	if out = modelTalk(t, home, "/connect\n"+nvidia+"\n2\n2"); !strings.Contains(out, "still connected by NVIDIA_API_KEY") || strings.Contains(out, testKey) {
		t.Fatalf("out=%s", out)
	}
}

// TestChatRemovesChatGPT (T022): the tokens go away also when the service cannot be told.
func TestChatRemovesChatGPT(t *testing.T) {
	home, _ := modelsTest(t, nil)
	old := agentDiscover
	defer func() { agentDiscover = old }()
	agentDiscover = func(context.Context, string, *http.Client) (openai.Discovery, error) {
		return openai.Discovery{}, errors.New("offline")
	}
	bindRoles(t, home, "big", "ceo")
	out := modelTalk(t, home, "/connect\n1\n2\n2")
	if _, ok := chatgptCredential(openai.NewStore(home)); ok || !strings.Contains(out, "another model: ceo") || !strings.Contains(out, "Logged out of ChatGPT") {
		t.Fatalf("out=%s", out)
	}
}

// TestChatReplacesAKey (T022): a connected provider asks for the new key, and a refused one keeps the old.
func TestChatReplacesAKey(t *testing.T) {
	server := chatServer(t)
	home := connectTestSetup(t, server.URL)
	keys := providers.NewStore(home)
	if err := keys.SaveKey("nvidia", "old-key"); err != nil {
		t.Fatal(err)
	}
	p, _, _ := keys.Find("nvidia")
	nvidia := providerNumber(t, home, "nvidia")
	modelTalk(t, home, "/connect\n"+nvidia+"\n1\nwrong-key\n")
	if key, _ := keys.Key(p); key != "old-key" {
		t.Fatal("a refused key replaced the old one")
	}
	modelTalk(t, home, "/connect\n"+nvidia+"\n1\n"+testKey)
	if key, _ := keys.Key(p); key != testKey {
		t.Fatal("the key was not replaced")
	}
}

// TestCancellingTheKeyCheckSavesNothing: Esc at any request of the check leaves the old key, and nothing is connected.
func TestCancellingTheKeyCheckSavesNothing(t *testing.T) {
	for stopAt := 1; stopAt <= 4; stopAt++ { // the listing, the public listing, the wrong key, the key
		ctx, cancel := context.WithCancel(context.Background())
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if requests++; requests == stopAt {
				cancel()
			}
			if r.Method == http.MethodPost {
				if r.Header.Get("Authorization") != "Bearer typo-key" {
					w.WriteHeader(403)
				}
				return
			}
			fmt.Fprint(w, `{"data":[{"id":"embed"}]}`)
		}))
		home := connectTestSetup(t, server.URL)
		keys := providers.NewStore(home)
		if err := keys.SaveKey("nvidia", "old-key"); err != nil {
			t.Fatal(err)
		}
		answers := []string{providerNumber(t, home, "nvidia"), "1", "typo-key"}
		ask := func(context.Context, string, tui.Choice) (string, bool) {
			answer := answers[0]
			answers = answers[1:]
			return answer, true
		}
		var out bytes.Buffer
		changed := chatConnect(ctx, home, ask, &out)
		p, _, _ := keys.Find("nvidia")
		if key, _ := keys.Key(p); changed || key != "old-key" || !strings.Contains(out.String(), "Cancelled; nothing was saved.") || strings.Contains(out.String(), "Connected") {
			t.Errorf("stopped at %d: changed=%v out=%s", stopAt, changed, out.String())
		}
		cancel()
		server.Close()
	}
}
