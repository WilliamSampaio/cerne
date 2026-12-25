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
	options, code := parseAgentOptions(args, stderr)
	if code != 0 {
		return code
	}
	if options.prompt == "" {
		fmt.Fprintln(stderr, "error: --prompt is required without a terminal")
		return 2
	}
	agentSession, code := openAgentSession(home, options, stdout, stderr, nil)
	if code != 0 {
		return code
	}
	defer agentSession.Close()
	return runAgentTurn(context.Background(), agentSession, options, stdout, stderr)
}

type agentOptions struct {
	prompt, model, resumeID, repo string
	maxSteps                      int
	allow                         map[string]bool
	json                          bool
}

func parseAgentOptions(args []string, stderr io.Writer) (agentOptions, int) {
	options := agentOptions{maxSteps: 50, allow: map[string]bool{}}
	usage := func(format string, values ...any) (agentOptions, int) {
		fmt.Fprintf(stderr, "error: "+format+"\n", values...)
		return options, 2
	}
	for i := 0; i < len(args); i++ {
		flag := args[i]
		if flag == "--json" {
			options.json = true
			continue
		}
		target := map[string]*string{"--prompt": &options.prompt, "--model": &options.model, "--resume": &options.resumeID, "--repo": &options.repo}[flag]
		if target == nil && flag != "--max-steps" && flag != "--allow" {
			return usage("unknown agent option %s", flag)
		}
		if i+1 >= len(args) || args[i+1] == "" {
			return usage("%s needs a value", flag)
		}
		i++
		value := args[i]
		switch flag {
		case "--max-steps":
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 || parsed > 200 {
				return usage("--max-steps must be a number from 1 to 200")
			}
			options.maxSteps = parsed
		case "--allow":
			for _, tool := range strings.Split(value, ",") {
				switch tool {
				case "edit":
					options.allow["edit_file"] = true
				case "shell":
					options.allow["shell"] = true
				case "":
				default:
					return usage("--allow takes edit, shell or both, not %q", tool)
				}
			}
		default:
			*target = value
		}
	}
	if options.resumeID != "" && (options.model != "" || options.repo != "") {
		return usage("--resume cannot be combined with --model or --repo")
	}
	for _, c := range options.resumeID {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
			return usage("invalid session ID")
		}
	}
	return options, 0
}

type agentApprover func(name string, arguments []byte, cwd string) (decision, source string)

// openAgentSession resolves the connection, model, working directory and tools once and holds the session lock.
func openAgentSession(home string, options agentOptions, stdout, stderr io.Writer, approve agentApprover) (*harnessagent.Session, int) {
	var log *session.Log
	var previous session.Projection
	if options.resumeID != "" {
		path := filepath.Join(home, ".cerne", "agent", "sessions", options.resumeID+".jsonl")
		if _, err := os.Stat(path); os.IsNotExist(err) {
			fmt.Fprintln(stderr, "error: agent-session-not-found")
			return nil, 3
		}
		var err error
		log, previous, err = session.Resume(path)
		if errors.Is(err, session.ErrBusy) {
			fmt.Fprintln(stderr, "error: agent-session-busy: the session is open in another process")
			return nil, 6
		}
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return nil, 1
		}
		if previous.Warning != "" {
			fmt.Fprintln(stderr, "warning:", previous.Warning)
		}
	}
	fail := func(code int, message ...any) (*harnessagent.Session, int) {
		if log != nil {
			log.Close()
		}
		fmt.Fprintln(stderr, message...)
		return nil, code
	}
	store := openai.NewStore(home)
	credentials, err := store.List()
	if err != nil || len(credentials) == 0 {
		return fail(4, "error: no ChatGPT connection")
	}
	model := options.model
	if log != nil {
		model = previous.Model
	} else if model == "" {
		model = modelSetOrDefault(store)
	}
	if model == "" {
		return fail(2, "error: choose a model with --model or agent models --set")
	}
	token, err := agentToken(context.Background(), store, credentials[0])
	if err != nil {
		return fail(4, "error:", safeAgentError(err))
	}
	client := &agentRetryConnection{store: store, credential: credentials[0], token: token, connection: agentConnection(token)}
	registry := &harnesstools.Registry{Root: previous.CWD, Policy: harnesstools.Policy{Allow: options.allow}}
	if log == nil {
		contextResult, err := agentContext(context.Background(), mustCWD(), options.repo)
		if err != nil {
			code := 1
			if err == wsctx.ErrRepoUnknown {
				code = 3
			} else if err == wsctx.ErrNoWorkspace {
				code = 2
			}
			return fail(code, "error:", err)
		}
		if contextResult.Warning != "" {
			fmt.Fprintln(stderr, "warning:", contextResult.Warning)
		}
		registry.Root = contextResult.CWD
		if log, err = session.Create(filepath.Join(store.Root, "sessions")); err != nil {
			return fail(1, "error: cannot create agent session")
		}
		if log.Append("session_started", 0, map[string]any{"cwd": registry.Root, "mode": contextResult.Mode, "workspace": contextResult.WorkspaceName, "repo": options.repo, "provider": "openai", "model": model, "instructions": harnessagent.Instructions(registry.Root, contextResult), "tools": registry.Definitions()}) != nil ||
			log.Append("context_loaded", 0, contextResult) != nil {
			return fail(1, "error: agent-session-write-failed")
		}
	}
	loop := harnessagent.Loop{Connection: client, Model: model, MaxSteps: options.maxSteps, ContextWindow: agentContextWindow(client, model), ExecuteContext: registry.ExecuteApproved}
	loop.Authorize = func(name string, arguments []byte) (string, string) {
		decision := registry.Policy.Decision(name, false)
		if decision.Decision == "refused" && approve != nil {
			return approve(name, arguments, registry.Root)
		}
		return decision.Decision, decision.Source
	}
	if !options.json {
		loop.OnText = func(delta string) error { _, err := io.WriteString(stdout, delta); return err }
	}
	return &harnessagent.Session{Loop: loop, Log: log}, 0
}

func runAgentTurn(ctx context.Context, agentSession *harnessagent.Session, options agentOptions, stdout, stderr io.Writer) int {
	result, status, err := agentSession.Turn(ctx, options.prompt)
	code, errorCode, hint := 0, "", ""
	switch status {
	case "interrupted":
		code = 130
	case "failed":
		errorCode = harnessagent.ErrorCode(err)
		code, hint = agentFailureExit(errorCode)
	}
	if options.json {
		value := map[string]any{"schema_version": 1, "status": status, "session_id": agentSession.Log.ID, "model": agentSession.Loop.Model, "final_text": result.Text, "steps": result.Steps, "tool_calls": map[string]int{"total": result.ToolCalls, "refused": result.Rejected, "failed": result.Failed}, "usage": result.Usage}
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
		newCommandOutput(stdout, stderr, outputOptions{JSON: options.json}).Error(errorCode, "error: "+safeAgentError(err), hint)
	}
	return code
}

// agentFailureExit gives the exit code and hint for an error code (contract of spec 035).
func agentFailureExit(errorCode string) (int, string) {
	switch errorCode {
	case "agent-usage-limit", "agent-service-unavailable":
		return 6, "Manage usage: https://chatgpt.com/settings/usage"
	case "agent-network-error", "agent-stream-interrupted":
		return 6, ""
	case "agent-login-required":
		return 4, "Run cerne agent login"
	case "agent-plan-not-eligible":
		return 4, ""
	default:
		return 1, ""
	}
}

func runAgentInteractive(stdout, stderr io.Writer, home, resumeID string) int {
	scanner := bufio.NewScanner(setupInput())
	signals, stopSignals := processSignals()
	defer stopSignals()
	approvedForSession := map[string]bool{}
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
	var args []string
	if resumeID != "" {
		args = []string{"--resume", resumeID}
	}
	options, code := parseAgentOptions(args, stderr)
	if code != 0 {
		return code
	}
	var agentSession *harnessagent.Session
	defer func() {
		if agentSession != nil {
			agentSession.Close()
		}
	}()
	for {
		if code := signals.ExitCode(); code != 0 {
			return code
		}
		fmt.Fprint(stderr, "> ")
		if !scanner.Scan() {
			return 0
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "/exit" {
			return 0
		}
		if line == "" {
			continue
		}
		// The session opens with the first message, so an empty visit leaves no log behind.
		if agentSession == nil {
			if agentSession, code = openAgentSession(home, options, stdout, stderr, approve); code != 0 {
				return code
			}
		}
		options.prompt = line
		if code := runAgentTurn(signals.Operation(), agentSession, options, stdout, stderr); code != 0 {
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
