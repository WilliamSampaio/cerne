package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/anthropic"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/chat"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/providers"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tui"
	"github.com/WilliamSampaio/cerne-cli/internal/prompt"
)

var agentKeyInput = func() io.Reader { return os.Stdin }

// agentProviderConnection opens a key provider's connection (spec 040). An empty anthropic key means the SDK's own credentials.
var agentProviderConnection = func(p providers.Provider, key string) (conn.Connection, error) {
	if p.Kind == providers.Anthropic {
		return anthropic.New(key), nil
	}
	return chat.New(p.BaseURL, key, &http.Client{Timeout: 10 * time.Minute}), nil
}

// chatgptCredential is the ChatGPT login, if there is one: a logout keeps the file without tokens.
func chatgptCredential(store openai.Store) (openai.Credential, bool) {
	credentials, err := store.List()
	if err != nil || len(credentials) == 0 || credentials[0].AccessToken == "" && credentials[0].RefreshToken == "" {
		return openai.Credential{}, false
	}
	return credentials[0], true
}

// agentConnected tells whether there is any login or key, without calling a provider.
func agentConnected(home string) bool {
	if _, ok := chatgptCredential(openai.NewStore(home)); ok {
		return true
	}
	keys := providers.NewStore(home)
	list, _ := keys.List()
	return slices.ContainsFunc(list, keys.Connected)
}

// agentRouter connects ChatGPT, when logged in, and every key provider with a key.
// chatgptErr says why ChatGPT is missing when a login exists but its token failed.
func agentRouter(ctx context.Context, home string) (router *conn.Router, chatgptErr error, err error) {
	router = &conn.Router{}
	store := openai.NewStore(home)
	if credential, ok := chatgptCredential(store); ok {
		token, tokenErr := agentToken(ctx, store, credential)
		if tokenErr == nil {
			router.Default = &agentRetryConnection{store: store, credential: credential, token: token, connection: agentConnection(token)}
		}
		chatgptErr = tokenErr
	}
	keys := providers.NewStore(home)
	list, err := keys.List()
	for _, p := range list {
		if keys.Connected(p) {
			router.Providers = append(router.Providers, p.Name)
		}
	}
	router.Open = func(name string) (conn.Connection, error) {
		p, ok, _ := keys.Find(name)
		if !ok || !keys.Connected(p) {
			return nil, &conn.Error{Category: conn.NotConnected}
		}
		key, _ := keys.Key(p)
		return agentProviderConnection(p, key)
	}
	return router, chatgptErr, err
}

// agentNotConnected explains a model whose provider has no connection.
func agentNotConnected(model string, chatgptErr error) string {
	provider, _ := conn.Split(model)
	if provider != "" {
		return "error: agent-not-connected: provider " + provider + " is not connected; run cerne agent connect " + provider
	}
	if chatgptErr != nil {
		return "error: " + safeAgentError(chatgptErr)
	}
	return "error: no ChatGPT connection; run cerne agent login"
}

func runAgentConnect(args []string, stdout, stderr io.Writer, home string) int {
	name, base := "", ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--base-url":
			if i+1 >= len(args) || args[i+1] == "" {
				fmt.Fprintln(stderr, "error: --base-url needs a value")
				return 2
			}
			base = args[i+1]
			i++
		case name == "":
			name = args[i]
		default:
			fmt.Fprintln(stderr, "error: the key is never an argument; cerne agent connect asks for it or reads one line of standard input")
			return 2
		}
	}
	if err := providers.ValidName(name); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 2
	}
	keys := providers.NewStore(home)
	p, found, err := keys.Find(name)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	switch {
	case p.Builtin && base != "":
		fmt.Fprintln(stderr, "error: --base-url is only for providers you add; "+name+" is built in")
		return 2
	case base != "":
		if err := providers.ValidBase(base); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
		p = providers.Custom(name, base)
	case !found:
		fmt.Fprintln(stderr, "error: unknown provider "+name+"; add an OpenAI-compatible one with --base-url URL")
		return 2
	}
	message, err := connectProvider(context.Background(), keys, p, base == "", func() (string, bool) {
		input, out := agentKeyInput(), stderr
		if file, ok := input.(*os.File); ok && terminalInput(file) {
			out = os.Stderr // the real terminal: stderr may arrive wrapped, and echo must go off
		}
		key, err := prompt.New(input, out, false).Secret(name + " API key")
		return key, err == nil
	})
	var connErr *conn.Error
	switch {
	case err == nil:
		fmt.Fprintf(stdout, "%s. Use --model %s:SLUG\n", message, name)
		return 0
	case errors.Is(err, errNoKey):
		fmt.Fprintln(stderr, "error: no key given")
		return 2
	case !errors.As(err, &connErr):
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	fmt.Fprintln(stderr, connectFailure(name, err))
	code, _ := agentFailureExit(harnessagent.ErrorCode(err), err)
	return code
}

var errNoKey = errors.New("no key given")

// connectProvider finds or asks for the provider's key, checks it with the provider and only then saves it. known lets
// it use the key in the environment and the Anthropic SDK's own credentials before asking.
func connectProvider(ctx context.Context, keys providers.Store, p providers.Provider, known bool, ask func() (string, bool)) (message string, err error) {
	check := func(key string) (int, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		c, err := agentProviderConnection(p, key)
		if err != nil {
			return 0, err
		}
		models, err := c.Models(ctx)
		return len(models), err
	}
	if known {
		if key, saved := keys.Key(p); key != "" && !saved {
			count, err := check(key)
			return fmt.Sprintf("Connected %s with %s from the environment: %d models", p.Name, p.Env, count), withoutKey(err, key)
		}
		if p.Kind == providers.Anthropic {
			// The SDK may find its own credentials (ANTHROPIC_AUTH_TOKEN, the ant CLI profile).
			if count, err := check(""); err == nil {
				return fmt.Sprintf("Connected %s with the Anthropic SDK credentials: %d models", p.Name, count), keys.SaveKey(p.Name, "")
			}
		}
	}
	key, ok := ask()
	if key = strings.TrimSpace(key); !ok || key == "" {
		return "", errNoKey
	}
	count, err := check(key)
	if err != nil {
		return "", withoutKey(err, key)
	}
	if !p.Builtin {
		if err := keys.Add(p); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("Connected %s: %d models", p.Name, count), keys.SaveKey(p.Name, key)
}

// withoutKey keeps a key that the provider repeats in its error out of what the person sees.
func withoutKey(err error, key string) error {
	if err == nil || key == "" || !strings.Contains(err.Error(), key) {
		return err
	}
	clean := &conn.Error{Category: conn.Network}
	var connErr *conn.Error
	if errors.As(err, &connErr) {
		clean.Category, clean.Provider = connErr.Category, connErr.Provider
	}
	clean.Cause = errors.New("the provider's message is hidden because it repeats the key")
	return clean
}

func connectFailure(name string, err error) string {
	if conn.IsCategory(err, conn.LoginRequired) {
		return "error: agent-login-required: " + name + " refused the key; nothing was saved"
	}
	return "error: " + harnessagent.ErrorCode(err) + ": " + safeAgentError(err)
}

// chatConnect is /connect: it connects a provider from the conversation. It tells whether one was connected.
func chatConnect(ctx context.Context, home string, ask agentAsk, out io.Writer) bool {
	keys := providers.NewStore(home)
	list, err := keys.List()
	if err != nil {
		fmt.Fprintln(out, "error:", err)
		return false
	}
	state := "not connected"
	if _, ok := chatgptCredential(openai.NewStore(home)); ok {
		state = "connected"
	}
	options := []tui.Option{{Label: "ChatGPT, in the browser · " + state}}
	for _, p := range list {
		state := "not connected"
		if key, saved := keys.Key(p); key != "" && !saved {
			state = "connected with " + p.Env
		} else if saved {
			state = "connected"
		}
		options = append(options, tui.Option{Label: p.Name + ", with an API key · " + state})
	}
	options = append(options, tui.Option{Label: "Add another provider (OpenAI-compatible)"})
	picked := pickOptions(ctx, ask, "Connect a provider", options, false)
	if picked == nil {
		return false
	}
	if picked[0] == 0 {
		return chatLogin(ctx, home, ask, out)
	}
	var p providers.Provider
	if picked[0] <= len(list) {
		p = list[picked[0]-1]
	} else if p = askProvider(ctx, keys, ask, out); p.Name == "" {
		return false
	}
	var message string
	for {
		asked := false
		message, err = connectProvider(ctx, keys, p, picked[0] <= len(list), func() (string, bool) {
			asked = true
			title := p.Name + " API key (hidden; Enter alone cancels)"
			return ask(ctx, title+": ", tui.Choice{Title: title, Secret: true, Cancel: true})
		})
		if !asked || !conn.IsCategory(err, conn.LoginRequired) {
			break
		}
		// Ask again at once: a second try typed in the conversation would send the key to the model.
		fmt.Fprintln(out, connectFailure(p.Name, err))
	}
	if errors.Is(err, errNoKey) {
		return false
	}
	if err != nil {
		fmt.Fprintln(out, connectFailure(p.Name, err))
		return false
	}
	fmt.Fprintln(out, message+".")
	return true
}

// connectInChat connects a provider, points the open conversation at it, and after the first connection goes on to the
// roles that still have no model.
func connectInChat(ctx context.Context, home string, run *agentRun, options *agentOptions, ask agentAsk, out io.Writer) {
	first := !agentConnected(home)
	if !chatConnect(ctx, home, ask, out) {
		return
	}
	if run != nil {
		router, _, err := agentRouter(ctx, home)
		if err != nil {
			fmt.Fprintln(out, "error:", err)
			return
		}
		run.models.use(router)
		run.runtime.Connection, run.session.Loop.Connection = router, router
	}
	if first && options.model == "" {
		saved, err := rolemodels.Load(rolemodels.Path(home))
		missing := func(role roles.Role) bool { return saved[role.Name].Model == "" }
		if err == nil && slices.ContainsFunc(agentRoleSet(home).Roles, missing) {
			chatAgents(ctx, home, run, options, ask, out)
		}
	}
}

// askProvider asks for the name and address of a new provider; an empty name means the person gave up.
func askProvider(ctx context.Context, keys providers.Store, ask agentAsk, out io.Writer) providers.Provider {
	line := func(title string, valid func(string) error) string {
		for {
			answer, ok := ask(ctx, title+" (Enter alone cancels): ", tui.Choice{Cancel: true})
			if answer = strings.TrimSpace(answer); !ok || answer == "" {
				return ""
			}
			err := valid(answer)
			if err == nil {
				return answer
			}
			fmt.Fprintln(out, "error:", err)
		}
	}
	name := line("Name, such as my-provider", func(name string) error {
		if _, found, _ := keys.Find(name); found {
			return fmt.Errorf("%s is already in the list", name)
		}
		return providers.ValidName(name)
	})
	if name == "" {
		return providers.Provider{}
	}
	base := line("Base URL, such as https://api.example.com/v1", providers.ValidBase)
	if base == "" {
		return providers.Provider{}
	}
	return providers.Custom(name, base)
}

func chatLogin(ctx context.Context, home string, ask agentAsk, out io.Writer) bool {
	oldURLWriter := agentLoginURLWriter
	agentLoginURLWriter = out
	defer func() { agentLoginURLWriter = oldURLWriter }()
	var credential openai.Credential
	err := whileWaiting(ctx, ask, "Waiting for the ChatGPT login in the browser", func(ctx context.Context) (err error) {
		credential, err = agentLogin(ctx, home, agentBrowser)
		return err
	})
	if errors.Is(err, context.Canceled) {
		fmt.Fprintln(out, "Login cancelled.")
		return false
	}
	if err != nil {
		fmt.Fprintln(out, "error: login failed:", safeAgentError(err))
		return false
	}
	fmt.Fprintf(out, "Connected ChatGPT account: %s\n", displayAccount(credential))
	return true
}

// whileWaiting runs work with a question open, so Esc, or Enter in the line-by-line text, cancels it.
func whileWaiting(ctx context.Context, ask agentAsk, title string, work func(context.Context) error) error {
	workCtx, stopWork := context.WithCancel(ctx)
	defer stopWork()
	askCtx, stopAsk := context.WithCancel(ctx)
	defer stopAsk()
	done := make(chan error, 1)
	go func() {
		done <- work(workCtx)
		stopAsk()
	}()
	ask(askCtx, title+" (Enter cancels) ", tui.Choice{Title: title, Options: []tui.Option{{Key: "cancel", Label: "Cancel"}}, Cancel: true})
	cancelled := askCtx.Err() == nil
	stopWork()
	if err := <-done; err == nil || !cancelled {
		return err // work may have finished just before the answer: then it counts
	}
	return context.Canceled
}

func runAgentDisconnect(args []string, stdout, stderr io.Writer, home string) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: cerne agent disconnect NAME")
		return 2
	}
	removed, err := providers.NewStore(home).Remove(args[0])
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	if !removed {
		fmt.Fprintln(stderr, "error: provider "+args[0]+" has nothing saved by Cerne")
		return 3
	}
	fmt.Fprintln(stdout, "Disconnected "+args[0])
	return 0
}
