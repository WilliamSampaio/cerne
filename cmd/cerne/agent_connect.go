package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/anthropic"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/chat"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/providers"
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

// agentRouter connects ChatGPT, when logged in, and every key provider with a key.
// chatgptErr says why ChatGPT is missing when a login exists but its token failed.
func agentRouter(ctx context.Context, home string) (router *conn.Router, chatgptErr error, err error) {
	router = &conn.Router{}
	store := openai.NewStore(home)
	if credentials, listErr := store.List(); listErr == nil && len(credentials) > 0 {
		token, tokenErr := agentToken(ctx, store, credentials[0])
		if tokenErr == nil {
			router.Default = &agentRetryConnection{store: store, credential: credentials[0], token: token, connection: agentConnection(token)}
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	check := func(key string) (int, error) {
		c, err := agentProviderConnection(p, key)
		if err != nil {
			return 0, err
		}
		models, err := c.Models(ctx)
		return len(models), err
	}
	key, _ := keys.Key(p)
	fromEnv := key != "" && base == ""
	if !fromEnv && p.Kind == providers.Anthropic {
		// The SDK may find its own credentials (ANTHROPIC_AUTH_TOKEN, the ant CLI profile).
		if count, err := check(""); err == nil {
			if err := keys.SaveKey(name, ""); err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			fmt.Fprintf(stdout, "Connected %s with the Anthropic SDK credentials: %d models\n", name, count)
			return 0
		}
	}
	if !fromEnv {
		input, out := agentKeyInput(), stderr
		if file, ok := input.(*os.File); ok && terminalInput(file) {
			out = os.Stderr // the real terminal: stderr may arrive wrapped, and echo must go off
		}
		key, err = prompt.New(input, out, false).Secret(name + " API key")
		if err != nil || key == "" {
			fmt.Fprintln(stderr, "error: no key given")
			return 2
		}
	}
	count, err := check(key)
	if err != nil {
		code := harnessagent.ErrorCode(err)
		exit, _ := agentFailureExit(code, err)
		if conn.IsCategory(err, conn.LoginRequired) {
			fmt.Fprintln(stderr, "error: agent-login-required: "+name+" refused the key; nothing was saved")
			return 4
		}
		fmt.Fprintln(stderr, "error: "+code+": "+safeAgentError(err))
		return exit
	}
	if fromEnv {
		fmt.Fprintf(stdout, "Connected %s with %s from the environment: %d models\n", name, p.Env, count)
		return 0
	}
	if !p.Builtin {
		if err := keys.Add(p); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
	}
	if err := keys.SaveKey(name, key); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(stdout, "Connected %s: %d models. Use --model %s:SLUG\n", name, count, name)
	return 0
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
