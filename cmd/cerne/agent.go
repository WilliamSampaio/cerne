package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	harnesstools "github.com/WilliamSampaio/cerne-cli/internal/harness/tools"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

var agentLogin = func(ctx context.Context, home string, browser func(string) error) (openai.Credential, error) {
	return openai.Login(ctx, openai.LoginConfig{Home: home, Browser: browser, OnURL: func(address string) { fmt.Fprintln(agentLoginURLWriter, "Open this URL in a browser:", address) }})
}
var agentBrowser = openai.OpenBrowser
var agentDiscover = openai.Discover
var agentLoginURLWriter io.Writer = os.Stderr
var agentConnection = func(token string) conn.Connection {
	return openai.New(openai.ClientConfig{APIBase: "https://api.openai.com/v1", Token: token})
}
var agentContext = wsctx.Load

const agentHelpEN = `Experimental: cerne agent may change in a minor release.

Usage:
  cerne agent login
  cerne agent logout
  cerne agent models [--set SLUG] [--json]
  cerne agent sessions [--limit N] [--cursor TOKEN] [--json]
  cerne agent [--prompt TEXT] [--resume ID] [--model SLUG] [--json]

Sign in with ChatGPT to let Cerne use eligible requests from your ChatGPT plan.
`
const agentHelpPT = `Experimental: cerne agent pode mudar em uma versão minor.

Uso:
  cerne agent login
  cerne agent logout
  cerne agent models [--set SLUG] [--json]
  cerne agent sessions [--limit N] [--cursor TOKEN] [--json]
  cerne agent [--prompt TEXTO] [--resume ID] [--model SLUG] [--json]

Continue com ChatGPT para usar solicitações elegíveis do seu plano ChatGPT.
`

func runAgent(args []string, stdout, stderr io.Writer, messages localizer, home string) int {
	pt := string(messages.language) == "pt-BR"
	if setupInputIsTerminal() && (len(args) == 0 || len(args) == 2 && args[0] == "--resume") {
		resumeID := ""
		if len(args) == 2 {
			resumeID = args[1]
		}
		return runAgentInteractive(stdout, stderr, home, resumeID)
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		if len(args) == 0 {
			fmt.Fprintln(stderr, "error: --prompt is required without a terminal")
			return 2
		}
		fmt.Fprint(stdout, agentText(pt))
		return 0
	}
	switch args[0] {
	case "login":
		return runAgentLogin(args[1:], stdout, stderr, home)
	case "logout":
		return runAgentLogout(args[1:], stdout, stderr, home)
	case "models":
		return runAgentModels(args[1:], stdout, stderr, home)
	case "sessions":
		return runAgentSessions(args[1:], stdout, stderr, home)
	default:
		return runAgentPrompt(args, stdout, stderr, home)
	}
}

func agentText(pt bool) string {
	if pt {
		return agentHelpPT
	}
	return agentHelpEN
}

func runAgentLogin(args []string, stdout, stderr io.Writer, home string) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "error: agent login takes no arguments")
		return 2
	}
	if !setupInputIsTerminal() {
		fmt.Fprintln(stderr, "error: cerne agent login needs a terminal")
		return 2
	}
	fmt.Fprintln(stderr, "Continue with ChatGPT")
	oldURLWriter := agentLoginURLWriter
	agentLoginURLWriter = stderr
	defer func() { agentLoginURLWriter = oldURLWriter }()
	credential, err := agentLogin(context.Background(), home, agentBrowser)
	if err != nil {
		fmt.Fprintln(stderr, "error: login failed:", safeAgentError(err))
		return 4
	}
	fmt.Fprintf(stdout, "Connected ChatGPT account: %s\n", displayAccount(credential))
	return 0
}

func runAgentLogout(args []string, stdout, stderr io.Writer, home string) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "error: agent logout takes no arguments")
		return 2
	}
	store := openai.NewStore(home)
	credentials, err := store.List()
	if err != nil || len(credentials) == 0 {
		fmt.Fprintln(stderr, "warning: no ChatGPT connection")
		return 0
	}
	credential := credentials[0]
	discovery, discoveryErr := agentDiscover(context.Background(), "https://auth.openai.com", nil)
	if discoveryErr == nil {
		revokeErr := store.Logout(context.Background(), openai.OAuthConfig{Discovery: discovery, ClientID: credential.ClientID}, credential.ClientID)
		if revokeErr != nil {
			fmt.Fprintln(stderr, "warning: remote revocation was not confirmed")
		}
	} else {
		_ = store.RemoveTokens(credential.ClientID)
		fmt.Fprintln(stderr, "warning: remote revocation was not confirmed")
	}
	fmt.Fprintln(stdout, "Logged out of ChatGPT")
	return 0
}

func runAgentModels(args []string, stdout, stderr io.Writer, home string) int {
	jsonOutput, modelSet := false, ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			jsonOutput = true
		case "--set":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --set needs a model")
				return 2
			}
			i++
			modelSet = args[i]
		default:
			fmt.Fprintln(stderr, "error: unknown agent models option", args[i])
			return 2
		}
	}
	store := openai.NewStore(home)
	credentials, err := store.List()
	if err != nil || len(credentials) == 0 {
		fmt.Fprintln(stderr, "error: no ChatGPT connection")
		return 4
	}
	token, err := agentToken(context.Background(), store, credentials[0])
	if err != nil {
		fmt.Fprintln(stderr, "error:", safeAgentError(err))
		return 4
	}
	client := &agentRetryConnection{store: store, credential: credentials[0], token: token, connection: agentConnection(token)}
	models, err := client.Models(context.Background())
	if err != nil {
		fmt.Fprintln(stderr, "error:", safeAgentError(err))
		return 4
	}
	if modelSet != "" {
		found := false
		for _, model := range models {
			if model.Slug == modelSet {
				found = true
				break
			}
		}
		if !found {
			fmt.Fprintln(stderr, "error: model unavailable")
			return 3
		}
		if err := os.WriteFile(filepath.Join(store.Root, "default-model"), []byte(modelSet), 0o600); err != nil {
			return 1
		}
	}
	if jsonOutput {
		_ = json.NewEncoder(stdout).Encode(map[string]any{"schema_version": 1, "default": modelSetOrDefault(store), "models": models})
		return 0
	}
	for _, model := range models {
		fmt.Fprintln(stdout, model.Slug)
	}
	return 0
}

func runAgentPrompt(args []string, stdout, stderr io.Writer, home string) int {
	return runAgentPromptSession(args, stdout, stderr, home, nil, nil, nil, context.Background())
}

func runAgentPromptSession(args []string, stdout, stderr io.Writer, home string, sessionID *string, approve func(string, []byte, string) (string, string), readHashes map[string]string, turnContext context.Context) int {
	var prompt, model, resumeID, repo string
	maxSteps := 50
	allow := map[string]bool{}
	jsonOutput := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--prompt":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --prompt needs text")
				return 2
			}
			i++
			prompt = args[i]
		case "--model":
			if i+1 >= len(args) {
				return 2
			}
			i++
			model = args[i]
		case "--resume":
			if i+1 >= len(args) {
				return 2
			}
			i++
			resumeID = args[i]
			if resumeID == "" {
				return 2
			}
		case "--repo":
			if i+1 >= len(args) {
				return 2
			}
			i++
			repo = args[i]
			if repo == "" {
				return 2
			}
		case "--max-steps":
			if i+1 >= len(args) {
				return 2
			}
			i++
			parsed, err := strconv.Atoi(args[i])
			if err != nil || parsed < 1 || parsed > 200 {
				return 2
			}
			maxSteps = parsed
		case "--allow":
			if i+1 >= len(args) {
				return 2
			}
			i++
			for _, value := range strings.Split(args[i], ",") {
				switch value {
				case "edit":
					allow["edit_file"] = true
				case "shell":
					allow["shell"] = true
				case "":
				default:
					return 2
				}
			}
		case "--json":
			jsonOutput = true
		default:
			fmt.Fprintln(stderr, "error: unknown agent option", args[i])
			return 2
		}
	}
	if prompt == "" {
		fmt.Fprintln(stderr, "error: --prompt is required without a terminal")
		return 2
	}
	if resumeID != "" && (model != "" || repo != "") {
		fmt.Fprintln(stderr, "error: --resume cannot be combined with --model or --repo")
		return 2
	}
	if resumeID != "" {
		for _, c := range resumeID {
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
				fmt.Fprintln(stderr, "error: invalid session ID")
				return 2
			}
		}
	}
	var resumed *session.Log
	var previous session.Projection
	if resumeID != "" {
		path := filepath.Join(home, ".cerne", "agent", "sessions", resumeID+".jsonl")
		if _, err := os.Stat(path); os.IsNotExist(err) {
			fmt.Fprintln(stderr, "error: agent-session-not-found")
			return 3
		}
		var err error
		resumed, previous, err = session.Resume(path)
		if errors.Is(err, session.ErrBusy) {
			fmt.Fprintln(stderr, "error: agent-session-busy: the session is open in another process")
			return 6
		}
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		defer resumed.Close()
		if previous.Warning != "" {
			fmt.Fprintln(stderr, "warning:", previous.Warning)
		}
	}
	store := openai.NewStore(home)
	credentials, err := store.List()
	if err != nil || len(credentials) == 0 {
		fmt.Fprintln(stderr, "error: no ChatGPT connection")
		return 4
	}
	if model == "" {
		model = modelSetOrDefault(store)
	}
	if resumed != nil {
		events, _, _ := session.Read(resumed.Path)
		if len(events) > 0 {
			var meta struct {
				Model string `json:"model"`
			}
			_ = json.Unmarshal(events[0].Data, &meta)
			model = meta.Model
		}
	}
	if model == "" {
		fmt.Fprintln(stderr, "error: choose a model with --model or agent models --set")
		return 2
	}
	token, err := agentToken(context.Background(), store, credentials[0])
	if err != nil {
		fmt.Fprintln(stderr, "error:", safeAgentError(err))
		return 4
	}
	client := &agentRetryConnection{store: store, credential: credentials[0], token: token, connection: agentConnection(token)}
	contextResult := wsctx.Result{Mode: "generic", CWD: mustCWD()}
	if resumed == nil {
		contextResult, err = agentContext(context.Background(), contextResult.CWD, repo)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			if err == wsctx.ErrRepoUnknown {
				return 3
			}
			if err == wsctx.ErrNoWorkspace {
				return 2
			}
			return 1
		}
		if contextResult.Warning != "" {
			fmt.Fprintln(stderr, "warning:", contextResult.Warning)
		}
	}
	registry := harnesstools.Registry{Root: contextResult.CWD, Policy: harnesstools.Policy{Allow: allow}, ReadHashes: readHashes}
	if resumed != nil {
		events, _, _ := session.Read(resumed.Path)
		var meta struct {
			CWD string `json:"cwd"`
		}
		if len(events) > 0 {
			_ = json.Unmarshal(events[0].Data, &meta)
			registry.Root = meta.CWD
		}
	}
	log, logErr := resumed, error(nil)
	if log == nil {
		log, logErr = session.Create(filepath.Join(store.Root, "sessions"))
	}
	if logErr != nil {
		fmt.Fprintln(stderr, "error: cannot create agent session")
		return 1
	}
	defer log.Close()
	if sessionID != nil {
		*sessionID = log.ID
	}
	instructions := harnessagent.Instructions(registry.Root, contextResult)
	if resumed == nil {
		if err := log.Append("session_started", 0, map[string]any{"cwd": registry.Root, "mode": contextResult.Mode, "workspace": contextResult.WorkspaceName, "repo": repo, "provider": "openai", "model": model, "instructions": instructions, "tools": registry.Definitions()}); err != nil {
			fmt.Fprintln(stderr, "error: agent-session-write-failed")
			return 1
		}
		if err := log.Append("context_loaded", 0, contextResult); err != nil {
			fmt.Fprintln(stderr, "error: agent-session-write-failed")
			return 1
		}
	} else {
		instructions = previous.Instructions
	}
	loop := harnessagent.Loop{Connection: client, Model: model, Instructions: instructions, Tools: registry.Definitions(), MaxSteps: maxSteps, Execute: registry.Execute, ContextWindow: agentContextWindow(client, model)}
	approvedOnce := false
	loop.Authorize = func(name string, arguments []byte) (string, string) {
		decision := registry.Policy.Decision(name, false)
		if decision.Decision == "refused" && approve != nil {
			decision.Decision, decision.Source = approve(name, arguments, registry.Root)
			approvedOnce = decision.Decision != "refused"
		}
		return decision.Decision, decision.Source
	}
	loop.ExecuteContext = func(ctx context.Context, name string, arguments []byte) (string, error) {
		if approvedOnce {
			registry.Policy.Allow[name] = true
			defer delete(registry.Policy.Allow, name)
			approvedOnce = false
		}
		return registry.ExecuteContext(ctx, name, arguments)
	}
	if resumed != nil {
		loop.History = previous.Items
		loop.Tools = previous.Tools
	}
	loop.Log = log
	loop.Turn = agentNextTurn(log.Path)
	if !jsonOutput {
		loop.OnText = func(delta string) error { _, err := io.WriteString(stdout, delta); return err }
	}
	result, err := loop.Run(turnContext, prompt)
	final := result.Text
	status := "completed"
	code, errorCode, hint := 0, "", ""
	if err != nil {
		if errors.Is(err, context.Canceled) {
			status, code = "interrupted", 130
		} else if errors.Is(err, harnessagent.ErrMaxSteps) {
			status = "max_steps"
		} else {
			status = "failed"
			code, errorCode, hint = agentPromptFailure(err)
		}
	}
	if appendErr := log.Append("turn_finished", loop.Turn, map[string]any{"outcome": status, "steps": result.Steps, "error_code": errorCode}); appendErr != nil {
		fmt.Fprintln(stderr, "error: agent-session-write-failed")
		return 1
	}
	if jsonOutput {
		value := map[string]any{"schema_version": 1, "status": status, "session_id": log.ID, "model": model, "final_text": final, "steps": result.Steps, "tool_calls": map[string]int{"total": result.ToolCalls, "refused": result.Rejected, "failed": result.Failed}, "usage": result.Usage}
		if status == "failed" {
			value["error"] = map[string]string{"code": errorCode, "message": safeAgentError(err), "hint": hint}
		}
		if outputErr := newCommandOutput(stdout, stderr, outputOptions{JSON: true}).Result(value); outputErr != nil {
			return 1
		}
	} else {
		fmt.Fprintln(stdout)
	}
	if status == "failed" {
		newCommandOutput(stdout, stderr, outputOptions{JSON: jsonOutput}).Error(errorCode, "error: "+safeAgentError(err), hint)
	}
	return code
}

func agentPromptFailure(err error) (int, string, string) {
	switch {
	case conn.IsCategory(err, conn.UsageLimit):
		return 6, "agent-usage-limit", "Manage usage: https://chatgpt.com/settings/usage"
	case conn.IsCategory(err, conn.Unavailable):
		return 6, "agent-service-unavailable", "Manage usage: https://chatgpt.com/settings/usage"
	case conn.IsCategory(err, conn.Network):
		return 6, "agent-network-error", ""
	case conn.IsCategory(err, conn.LoginRequired):
		return 4, "agent-login-required", "Run cerne agent login"
	case conn.IsCategory(err, conn.NotEligible):
		return 4, "agent-plan-not-eligible", ""
	case strings.Contains(err.Error(), "agent-session-write-failed"):
		return 1, "agent-session-write-failed", ""
	case strings.Contains(err.Error(), "agent-stream-interrupted"):
		return 6, "agent-stream-interrupted", ""
	default:
		return 1, "agent-model-failed", ""
	}
}

func runAgentInteractive(stdout, stderr io.Writer, home, resumeID string) int {
	scanner := bufio.NewScanner(setupInput())
	signals, stopSignals := processSignals()
	defer stopSignals()
	approvedForSession := map[string]bool{}
	readHashes := map[string]string{}
	approve := func(name string, arguments []byte, cwd string) (string, string) {
		if approvedForSession[name] {
			return "approved_for_session", "user"
		}
		var input map[string]any
		_ = json.Unmarshal(arguments, &input)
		if name == "shell" {
			fmt.Fprintf(stderr, "Shell in %s: %v (timeout: %v seconds)\n", cwd, input["command"], input["timeout_seconds"])
		} else if name == "edit_file" {
			fmt.Fprintf(stderr, "--- %v\n+++ %v\n@@\n-%v\n+%v\n", input["path"], input["path"], input["old_text"], input["new_text"])
		}
		fmt.Fprint(stderr, "Approve? [y] yes, [a] allow for this session, [n] no: ")
		if !scanner.Scan() {
			return "refused", "user"
		}
		switch strings.ToLower(strings.TrimSpace(scanner.Text())) {
		case "y":
			return "approved", "user"
		case "a":
			approvedForSession[name] = true
			return "approved_for_session", "user"
		default:
			return "refused", "user"
		}
	}
	for {
		if code := signals.ExitCode(); code != 0 {
			return code
		}
		fmt.Fprint(stderr, "> ")
		if !scanner.Scan() {
			return 0
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "/exit" || line == "" {
			if line == "/exit" {
				return 0
			}
			continue
		}
		args := []string{"--prompt", line}
		if resumeID != "" {
			args = append(args, "--resume", resumeID)
		}
		if code := runAgentPromptSession(args, stdout, stderr, home, &resumeID, approve, readHashes, signals.Operation()); code != 0 {
			if code == 130 && signals.ExitCode() == 0 {
				fmt.Fprintln(stderr, "Interrupted turn")
				continue
			}
			return code
		}
	}
}

var mustCWD = func() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

// agentNextTurn numbers the turn by the user messages already in the log, so resumed sessions keep counting.
func agentNextTurn(path string) int {
	events, _, _ := session.Read(path)
	turn := 1
	for _, event := range events {
		if event.Type == "user_message" {
			turn++
		}
	}
	return turn
}

// agentContextWindow reads the model's window from the listing; 0 makes compaction use its conservative default.
func agentContextWindow(client conn.Connection, model string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	models, err := client.Models(ctx)
	if err != nil {
		return 0
	}
	for _, item := range models {
		if item.Slug == model {
			return item.ContextWindow
		}
	}
	return 0
}

func modelSetOrDefault(store openai.Store) string {
	data, _ := os.ReadFile(filepath.Join(store.Root, "default-model"))
	return strings.TrimSpace(string(data))
}
func displayAccount(credential openai.Credential) string {
	if credential.Email != "" {
		return credential.Email
	}
	return credential.Subject
}
func safeAgentError(err error) string {
	value := err.Error()
	for _, secret := range []string{"access_token", "refresh_token", "code_verifier"} {
		value = strings.ReplaceAll(value, secret, "[redacted]")
	}
	return value
}

func agentToken(ctx context.Context, store openai.Store, credential openai.Credential) (string, error) {
	if credential.RefreshToken == "" || credential.AccessExpiresAt.IsZero() || time.Now().Before(credential.AccessExpiresAt.Add(-60*time.Second)) {
		return credential.AccessToken, nil
	}
	discovery, err := agentDiscover(ctx, "https://auth.openai.com", nil)
	if err != nil {
		return "", err
	}
	updated, err := store.Refresh(ctx, openai.OAuthConfig{Discovery: discovery, ClientID: credential.ClientID}, credential.ClientID)
	if err != nil {
		return "", err
	}
	return updated.AccessToken, nil
}

type agentRetryConnection struct {
	store      openai.Store
	credential openai.Credential
	token      string
	connection conn.Connection
}

func (c *agentRetryConnection) refresh(ctx context.Context) error {
	if c.credential.RefreshToken == "" {
		return &conn.Error{Category: conn.LoginRequired}
	}
	discovery, err := agentDiscover(ctx, "https://auth.openai.com", nil)
	if err != nil {
		return err
	}
	updated, err := c.store.RefreshAfterUnauthorized(ctx, openai.OAuthConfig{Discovery: discovery, ClientID: c.credential.ClientID}, c.credential.ClientID, c.token)
	if err != nil {
		return err
	}
	c.token = updated.AccessToken
	c.connection = agentConnection(c.token)
	return nil
}

func (c *agentRetryConnection) Models(ctx context.Context) ([]conn.Model, error) {
	models, err := c.connection.Models(ctx)
	if !conn.IsCategory(err, conn.LoginRequired) {
		return models, err
	}
	if err := c.refresh(ctx); err != nil {
		return nil, err
	}
	return c.connection.Models(ctx)
}

func (c *agentRetryConnection) Stream(ctx context.Context, request conn.Request, emit func(conn.Event) error) error {
	err := c.connection.Stream(ctx, request, emit)
	if !conn.IsCategory(err, conn.LoginRequired) {
		return err
	}
	if err := c.refresh(ctx); err != nil {
		return err
	}
	return c.connection.Stream(ctx, request, emit)
}
