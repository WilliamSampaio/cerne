package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/ceo"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/chat"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/skills"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tui"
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
  cerne agent connect NAME [--base-url URL]
  cerne agent disconnect NAME
  cerne agent models [--set [PROVIDER:]SLUG --role NAME [--effort low|medium|high|default]] [--json]
  cerne agent sessions [--limit N] [--cursor TOKEN] [--json]
  cerne agent roles [--json]
  cerne agent skills [--always NAME | --never NAME] [--json]
  cerne agent teams [--json]
  cerne agent [--prompt TEXT] [--resume ID] [--model SLUG [--effort LEVEL]] [--role NAME] [--budget N] [--plain] [--json]
  cerne agent --resume ID --approve-plan [--json]
              [--max-depth N] [--max-agents N] [--subagent-timeout DURATION] [--max-steps N]
  cerne agent --team NAME --prompt GOAL [--criteria TEXT]... [--input TEXT]... [--json]
  cerne agent flows [--json]
  cerne agent bind CAPABILITY TEAM | --unset CAPABILITY | --list [--json]
  cerne agent --flow NAME --prompt GOAL [--approve STEP]... [--budget N] [--retry-interrupted] [--json]

Without --role, --team or --flow you talk with the CEO: it answers, or proposes a team or a flow for you to approve
([a] approve, [e] adjust, [r] reject). A team that only reads starts at once. Without a terminal a proposal pauses
the session (exit 2); approve it with --resume ID --approve-plan. --role assistant keeps the single agent.
In a terminal cerne agent opens the terminal view (input and status at the bottom); --plain keeps the line-by-line text.
Roles come from .cerne/roles, ~/.cerne/agent/roles or the built-in ones (cerne agent roles lists them).
Each role uses the model and effort you choose for it, in /agents or with models --set SLUG --role NAME; a role
without one does not run. --model, with its --effort, serves the main role and the roles without a choice.
Skills come from .agents/skills, ~/.agents/skills or the built-in ponytail; $NAME in a message sends one. --always
puts one in the instructions of every agent that writes, in all projects; --never takes it out.
Teams come from .cerne/teams, ~/.cerne/agent/teams or the built-in explore, plan, implement-review, review
and council (the CEO's own, through ask_council).
Flows come from .cerne/flows, ~/.cerne/agent/flows or the built-in generic.
Limits: --max-depth 1-3 (default 2), --max-agents 1-16 (default 4), --subagent-timeout 1m-2h (default 15m),
--max-steps 1-200 per agent (default 50).
Roles with web: true read public web pages with web_fetch. Each host is asked once per session; without a terminal
allow hosts with --allow-host HOST (repeatable) or every host with --allow-web.

In the conversation /connect connects a provider; with none connected, cerne agent starts there.
Sign in with ChatGPT to let Cerne use eligible requests from your ChatGPT plan.
Or connect a provider with an API key: cerne agent connect nvidia | anthropic, or NAME --base-url URL
for any OpenAI-compatible API, then use --model PROVIDER:SLUG. Keys are read without echo or from one line
of standard input, never from an argument; NVIDIA_API_KEY, ANTHROPIC_API_KEY or CERNE_<NAME>_API_KEY win.
`
const agentHelpPT = `Experimental: cerne agent pode mudar em uma versão minor.

Uso:
  cerne agent login
  cerne agent logout
  cerne agent connect NOME [--base-url URL]
  cerne agent disconnect NOME
  cerne agent models [--set [PROVEDOR:]SLUG --role NOME [--effort low|medium|high|default]] [--json]
  cerne agent sessions [--limit N] [--cursor TOKEN] [--json]
  cerne agent roles [--json]
  cerne agent skills [--always NOME | --never NOME] [--json]
  cerne agent teams [--json]
  cerne agent [--prompt TEXTO] [--resume ID] [--model SLUG [--effort NÍVEL]] [--role NOME] [--budget N] [--plain] [--json]
  cerne agent --resume ID --approve-plan [--json]
              [--max-depth N] [--max-agents N] [--subagent-timeout DURAÇÃO] [--max-steps N]
  cerne agent --team NOME --prompt OBJETIVO [--criteria TEXTO]... [--input TEXTO]... [--json]
  cerne agent flows [--json]
  cerne agent bind CAPACIDADE EQUIPE | --unset CAPACIDADE | --list [--json]
  cerne agent --flow NOME --prompt OBJETIVO [--approve ETAPA]... [--budget N] [--retry-interrupted] [--json]

Sem --role, --team ou --flow você conversa com o CEO: ele responde, ou propõe uma equipe ou um fluxo para você aprovar
([a] aprovar, [e] ajustar, [r] recusar). Uma equipe que só lê começa direto. Sem terminal, a proposta pausa a sessão
(código 2); aprove com --resume ID --approve-plan. --role assistant mantém o agente único.
Num terminal, cerne agent abre a tela do terminal (entrada e status embaixo); --plain mantém o texto linha a linha.
Papéis vêm de .cerne/roles, ~/.cerne/agent/roles ou dos embutidos (cerne agent roles lista todos).
Cada papel usa o modelo e o effort que você escolhe, em /agents ou com models --set SLUG --role NOME; sem escolha, o
papel não roda. --model, com seu --effort, vale para o papel principal e para os papéis sem escolha.
Skills vêm de .agents/skills, ~/.agents/skills ou da ponytail embutida; $NOME numa mensagem envia uma. --always
põe uma nas instruções de todo agente que escreve, em todos os projetos; --never a tira.
Equipes vêm de .cerne/teams, ~/.cerne/agent/teams ou das embutidas explore, plan, implement-review, review
e council (só do CEO, por ask_council).
Fluxos vêm de .cerne/flows, ~/.cerne/agent/flows ou do embutido generic.
Limites: --max-depth 1-3 (padrão 2), --max-agents 1-16 (padrão 4), --subagent-timeout 1m-2h (padrão 15m),
--max-steps 1-200 por agente (padrão 50).
Papéis com web: true leem páginas públicas com web_fetch. Cada site é perguntado uma vez por sessão; sem terminal,
libere sites com --allow-host SITE (repetível) ou todos com --allow-web.

Na conversa, /connect conecta um provedor; sem nenhum, cerne agent começa por ali.
Continue com ChatGPT para usar solicitações elegíveis do seu plano ChatGPT.
Ou conecte um provedor por chave de API: cerne agent connect nvidia | anthropic, ou NOME --base-url URL
para qualquer API compatível com a OpenAI, e use --model PROVEDOR:SLUG. A chave é lida sem eco ou de uma
linha da entrada padrão, nunca de um argumento; NVIDIA_API_KEY, ANTHROPIC_API_KEY ou CERNE_<NOME>_API_KEY valem antes.
`

func runAgent(args []string, stdout, stderr io.Writer, messages localizer, home string) int {
	pt := string(messages.language) == "pt-BR"
	if setupInputIsTerminal() && (len(args) == 0 || strings.HasPrefix(args[0], "--") && args[0] != "--help" && !slices.Contains(args, "--prompt")) {
		return runAgentInteractive(stdout, stderr, home, args)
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
	case "connect":
		return runAgentConnect(args[1:], stdout, stderr, home)
	case "disconnect":
		return runAgentDisconnect(args[1:], stdout, stderr, home)
	case "models":
		return runAgentModels(args[1:], stdout, stderr, home)
	case "sessions":
		return runAgentSessions(args[1:], stdout, stderr, home)
	case "roles":
		return runAgentRoles(args[1:], stdout, stderr, home)
	case "skills":
		return runAgentSkills(args[1:], stdout, stderr, home)
	case "teams":
		return runAgentTeams(args[1:], stdout, stderr, home)
	case "flows":
		return runAgentFlows(args[1:], stdout, stderr, home)
	case "bind":
		return runAgentBind(args[1:], stdout, stderr, home)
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

func runAgentPrompt(args []string, stdout, stderr io.Writer, home string) int {
	options, code := parseAgentOptions(args, stderr)
	if code != 0 {
		return code
	}
	if options.resumeID != "" {
		if code, handled := resumeAgentTeam(home, options, stdout, stderr); handled {
			return code
		}
	}
	if options.flow != "" || options.resumeID != "" && agentFlowSession(home, options.resumeID) {
		return runAgentFlow(home, options, stdout, stderr)
	}
	if options.prompt == "" && !options.approvePlan {
		fmt.Fprintln(stderr, "error: --prompt is required without a terminal")
		return 2
	}
	run, code := openAgentSession(context.Background(), home, options, stdout, stderr, nil, nil)
	if code != 0 {
		return code
	}
	defer run.session.Close()
	if options.approvePlan {
		code, _, ran := settleProposal(context.Background(), run, home, options, nil, stdout, stderr)
		if !ran {
			fmt.Fprintln(stderr, "error: no proposal of this session waits for approval")
			return 2
		}
		return code
	}
	if options.team != "" {
		return runAgentTeam(context.Background(), run, options, stdout, stderr)
	}
	skill, text, err := findSkill(options.prompt, skills.Dirs(run.runtime.WorkRoot, home))
	if err != nil {
		code, errorCode := 2, "agent-skill-invalid"
		if errors.Is(err, errUnknownSkill) {
			code, errorCode = 3, "agent-skill-not-found"
		}
		newCommandOutput(stdout, stderr, outputOptions{JSON: options.json}).Error(errorCode, "error: "+err.Error(), "")
		return code
	}
	if skill != nil && slices.Contains(run.active, skill.Name) {
		if text == "" {
			newCommandOutput(stdout, stderr, outputOptions{JSON: options.json}).Error("agent-skill-invalid", "error: skill "+skill.Name+" is already active; add a message to send", "")
			return 2
		}
		fmt.Fprintln(stderr, "Skill "+skill.Name+" is already active in this conversation.")
		skill = nil
	}
	run.session.Loop.Skill, options.prompt = skill, text
	code = runAgentTurn(context.Background(), run, options, stdout, stderr)
	if code == ceoProposed {
		code, _, _ = settleProposal(context.Background(), run, home, options, nil, stdout, stderr)
	}
	return code
}

type agentOptions struct {
	prompt, model, resumeID, repo, role string
	effort                              string             // of --model; empty is default
	main                                rolemodels.Binding // chosen with /model before the session, for the main role only
	needs                               []string           // roles a flow will use: they need a model before the session opens
	team, flow                          string
	criteria, inputs, approve           []string
	budget                              int
	retryInterrupted                    bool
	approvePlan                         bool      // --approve-plan: approve the pending CEO proposal (spec 039)
	input                               io.Reader // the terminal reader when a conversation hands over to a flow
	allow                               map[string]bool
	json                                bool
	plain                               bool // --plain: line-by-line text even in a terminal (spec 043)
	limits                              harnessagent.Limits
	limitFlags                          bool // a limit was given on the command line
}

func parseAgentOptions(args []string, stderr io.Writer) (agentOptions, int) {
	options := agentOptions{allow: map[string]bool{}, limits: harnessagent.DefaultLimits}
	usage := func(format string, values ...any) (agentOptions, int) {
		fmt.Fprintf(stderr, "error: "+format+"\n", values...)
		return options, 2
	}
	number := func(value string, low, high int) (int, bool) {
		parsed, err := strconv.Atoi(value)
		return parsed, err == nil && parsed >= low && parsed <= high
	}
	for i := 0; i < len(args); i++ {
		flag := args[i]
		if flag == "--json" {
			options.json = true
			continue
		}
		if flag == "--retry-interrupted" {
			options.retryInterrupted = true
			continue
		}
		if flag == "--plain" {
			options.plain = true
			continue
		}
		if flag == "--approve-plan" {
			options.approvePlan = true
			continue
		}
		if flag == "--allow-web" {
			options.allow["web_fetch:*"] = true // every host, an explicit choice of whoever runs it (spec 039)
			continue
		}
		target := map[string]*string{"--prompt": &options.prompt, "--model": &options.model, "--effort": &options.effort, "--resume": &options.resumeID, "--repo": &options.repo, "--role": &options.role, "--team": &options.team, "--flow": &options.flow}[flag]
		if target == nil && !slices.Contains([]string{"--max-steps", "--allow", "--max-depth", "--max-agents", "--subagent-timeout", "--criteria", "--input", "--approve", "--budget", "--allow-host"}, flag) {
			return usage("unknown agent option %s", flag)
		}
		if i+1 >= len(args) || args[i+1] == "" {
			return usage("%s needs a value", flag)
		}
		i++
		value := args[i]
		var ok bool
		switch flag {
		case "--max-steps":
			if options.limits.MaxSteps, ok = number(value, 1, 200); !ok {
				return usage("--max-steps must be a number from 1 to 200")
			}
			options.limitFlags = true
		case "--max-depth":
			if options.limits.MaxDepth, ok = number(value, 1, 3); !ok {
				return usage("--max-depth must be a number from 1 to 3")
			}
			options.limitFlags = true
		case "--max-agents":
			if options.limits.MaxConcurrent, ok = number(value, 1, 16); !ok {
				return usage("--max-agents must be a number from 1 to 16")
			}
			options.limitFlags = true
		case "--subagent-timeout":
			timeout, err := time.ParseDuration(value)
			if err != nil || timeout < time.Minute || timeout > 2*time.Hour {
				return usage("--subagent-timeout must be a duration from 1m to 2h")
			}
			options.limits.SubagentTimeoutS = int(timeout.Seconds())
			options.limitFlags = true
		case "--approve":
			options.approve = append(options.approve, value)
		case "--allow-host":
			host := strings.ToLower(value)
			if strings.ContainsAny(host, "/:@ ") {
				return usage("--allow-host takes a host name, like docs.example.com, not %q", value)
			}
			options.allow["web_fetch:"+host] = true
		case "--budget":
			if options.budget, ok = number(value, 1, 1<<40); !ok {
				return usage("--budget must be a positive number of tokens")
			}
		case "--criteria", "--input":
			list, most, size := &options.criteria, 20, 1000
			if flag == "--input" {
				list, size = &options.inputs, 8000
			}
			if len(*list) == most || len([]rune(value)) > size {
				return usage("%s takes up to %d values of up to %d characters", flag, most, size)
			}
			*list = append(*list, value)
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
	if options.resumeID != "" && (options.model != "" || options.repo != "" || options.role != "" || options.limitFlags) {
		return usage("--resume cannot be combined with --model, --repo, --role or limit options; the session keeps its own")
	}
	if options.effort != "" && options.model == "" {
		return usage("--effort needs --model; for a role use cerne agent models --set SLUG --role NAME --effort LEVEL")
	}
	if options.effort != "" && !slices.Contains(rolemodels.Efforts, options.effort) {
		return usage("--effort must be low, medium, high or default")
	}
	if options.flow != "" && (options.prompt == "" || options.team != "" || options.role != "" || options.resumeID != "") {
		return usage("--flow needs --prompt and cannot be combined with --team, --role or --resume")
	}
	ceoSession := options.flow == "" && options.team == "" && options.role == "" && options.resumeID == ""
	if options.flow == "" && options.resumeID == "" && (options.approve != nil || options.retryInterrupted) {
		return usage("--approve and --retry-interrupted need --flow or --resume")
	}
	if options.budget != 0 && options.flow == "" && !ceoSession {
		return usage("--budget needs --flow, or a conversation with the CEO")
	}
	if options.approvePlan && options.resumeID == "" {
		return usage("--approve-plan needs --resume ID of a session waiting for plan approval")
	}
	if options.resumeID != "" && options.budget != 0 {
		return usage("--budget cannot change on --resume; answer the budget pause to raise it")
	}
	if options.team == "" && (options.criteria != nil || options.inputs != nil) {
		return usage("--criteria and --input need --team")
	}
	if options.team != "" && (options.prompt == "" || options.role != "" || options.resumeID != "") {
		return usage("--team needs --prompt and cannot be combined with --role or --resume")
	}
	if ceoSession {
		options.role = "ceo" // spec 039: the CEO is the default; --role assistant keeps spec 035
	}
	for _, c := range options.resumeID {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
			return usage("invalid session ID")
		}
	}
	return options, 0
}

// agentRun is an open session and the runtime its agents share.
type agentRun struct {
	session *harnessagent.Session
	runtime *harnessagent.Runtime
	role    string
	team    teams.Team // set with --team
	ceo     *ceoState  // set when the main agent is the CEO
	models  *modelCatalog
	active  []string // always-active skills in the main agent's instructions
}

// modelNotChosen is openAgentSession's answer when the person was asked for a model and gave none: nothing was opened.
const modelNotChosen = -2

// openAgentSession resolves the connection, role, model, working directory and tools once and holds the session lock.
// ask, when set, lets it ask for the model of a role that has none.
func openAgentSession(ctx context.Context, home string, options agentOptions, stdout, stderr io.Writer, approve harnessagent.Approver, ask agentAsk) (*agentRun, int) {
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
	fail := func(code int, message ...any) (*agentRun, int) {
		if log != nil {
			log.Close()
		}
		fmt.Fprintln(stderr, message...)
		return nil, code
	}
	store := openai.NewStore(home)
	client, chatgptErr, err := agentRouter(context.Background(), home)
	if err != nil {
		return fail(1, "error:", err)
	}
	if client.Default == nil && len(client.Providers) == 0 {
		return fail(4, agentNotConnected("", chatgptErr))
	}
	warn := func(message string) { fmt.Fprintln(stderr, "warning:", message) }
	sessionModel := rolemodels.Binding{Model: options.model, Effort: options.effort}
	if log != nil {
		sessionModel = rolemodels.Binding{Model: previous.SessionModel, Effort: previous.SessionEffort}
	}
	if sessionModel.Effort == "" {
		sessionModel.Effort = rolemodels.DefaultEffort
	}
	catalog := newModelCatalog(home, client, sessionModel)
	if log == nil && options.model != "" && catalog.refusesEffort(sessionModel.Model, sessionModel.Effort) {
		return fail(2, "error: "+sessionModel.Model+" is not known to take effort "+sessionModel.Effort+"; leave --effort out")
	}
	runtime := &harnessagent.Runtime{Connection: client, Home: home, Allow: options.allow, Approve: approve, Model: catalog.binding,
		ContextWindow: func(slug string) int {
			if model, _ := catalog.find(slug); model.ContextWindow > 0 {
				return model.ContextWindow
			}
			if provider, _ := conn.Split(slug); provider != "" {
				return chat.DefaultWindow // FR-009: a key provider that lists no window
			}
			return 0
		}, Warn: warn}
	var model rolemodels.Binding // the main agent's
	var role roles.Role
	if log != nil {
		// A resumed session keeps its role, access, limits and model; spec 035 logs have none and keep 035 behaviour.
		runtime.Root, runtime.WorkRoot, runtime.Context = previous.CWD, previous.WorkRoot, wsctx.Result{Mode: "generic"}
		_ = json.Unmarshal(previous.Context, &runtime.Context)
		if runtime.WorkRoot == "" {
			runtime.WorkRoot = previous.CWD
		}
		runtime.Limits = harnessagent.Limits{MaxSteps: options.limits.MaxSteps}
		_ = json.Unmarshal(previous.Limits, &runtime.Limits)
		role = roles.Role{Name: previous.Role, Access: previous.Access, Skills: previous.Skills}
		runtime.SubagentsBefore = previous.Subagents
		model = rolemodels.Binding{Model: previous.Model, Effort: previous.Effort}
		if model.Effort == "" {
			model.Effort = rolemodels.DefaultEffort // a log from before spec 045
		}
	} else {
		contextResult, err := agentContext(context.Background(), mustCWD(), options.repo)
		if err != nil {
			return fail(agentContextExit(err), "error:", err)
		}
		if contextResult.Warning != "" {
			fmt.Fprintln(stderr, "warning:", contextResult.Warning)
		}
		runtime.Root, runtime.WorkRoot, runtime.Context, runtime.Limits = contextResult.CWD, agentWorkRoot(contextResult), contextResult, options.limits
	}
	runtime.Roles = roles.Load(runtime.WorkRoot, filepath.Join(store.Root, "roles"))
	if ask != nil {
		runtime.ChooseModels = func(ctx context.Context, names []string) {
			catalog.chooseMissing(ctx, ask, stderr, runtime.Roles, names)
		}
	}
	runtime.Teams = loadAgentTeams(runtime.WorkRoot, home, runtime.Roles)
	var team teams.Team
	if options.team != "" {
		var ok bool
		if team, ok = runtime.Teams.Find(options.team); !ok {
			if problem, invalid := runtime.Teams.Rejected(options.team); invalid {
				return fail(2, "error: "+problem.Code+": "+problem.Message)
			}
			return fail(3, "error: agent-team-not-found: no team named "+options.team+"; run cerne agent teams")
		}
	}
	if log == nil {
		name := options.role
		if team.Coordination == "leader" {
			name = team.Leader
		} else if team.Coordination == "single" {
			name = team.Roles[0]
		}
		if name == "" {
			name = "assistant"
		}
		found, ok := runtime.Roles.Find(name)
		if !ok {
			return fail(3, "error: agent-role-not-found: no role named "+name+"; run cerne agent roles")
		}
		role = found
		if model = options.main; model.Model == "" && options.model != "" {
			model = sessionModel
		}
		if model.Model != "" {
			if provider, _ := conn.Split(model.Model); !client.Has(provider) {
				return fail(4, agentNotConnected(model.Model, chatgptErr))
			}
		}
		needs := slices.Concat(options.needs, team.Members())
		// A flow and a scripted or panel team only run other agents, so their main role needs no model.
		mainRuns := options.flow == "" && (team.Name == "" || team.Coordination == "leader" || team.Coordination == "single")
		if mainRuns && model.Model == "" {
			needs = append(needs, name)
		}
		err := runtime.RequireModels(ctx, needs...)
		if err == nil && mainRuns && model.Model == "" {
			model, err = catalog.binding(name)
		}
		if err != nil {
			code, errorCode := 2, harnessagent.ErrorCode(err)
			if errorCode != "agent-role-without-model" {
				code, errorCode = 1, "agent-role-models-invalid"
			} else if ask != nil {
				code = modelNotChosen
			}
			newCommandOutput(stdout, stderr, outputOptions{JSON: options.json}).Error(errorCode, "error: "+errorCode+": "+safeAgentError(err), noModelHint(err))
			return nil, code
		}
	} else if model.Model == "" && !agentFlowSession(home, options.resumeID) {
		return fail(2, "error: the session has no model; start a new one")
	} else if provider, _ := conn.Split(model.Model); model.Model != "" && !client.Has(provider) {
		return fail(4, agentNotConnected(model.Model, chatgptErr))
	}
	runtime.Scheduler = harnessagent.NewScheduler(runtime.Limits.MaxConcurrent)
	var ceoRun *ceoState
	if role.Name == "ceo" && team.Name == "" {
		if role.Access != "read" {
			return fail(2, "error: role-ceo-invalid: the ceo role only reads; set access: read")
		}
		budget := options.budget
		if log != nil { // a resumed session keeps the --budget it started with (FR-024)
			budget = sessionBudget(log.Path)
		}
		ceoRun = newCEOState(runtime, home, budget)
		ceoRun.main = model
		role.Instructions += ceo.Summary(ceoRun.catalog) // a resumed session keeps the instructions it logged
	}
	main := harnessagent.Agent{ID: "main", Role: role.Name, Access: role.Access}
	if log == nil {
		if log, err = session.Create(filepath.Join(store.Root, "sessions")); err != nil {
			return fail(1, "error: cannot create agent session")
		}
	}
	runtime.Log = log
	var problems []error
	runtime.Always, problems = skills.LoadActive(agentSkillsPath(home), skills.Dirs(runtime.WorkRoot, home))
	for _, problem := range problems {
		warn(problem.Error())
	}
	if text := alwaysText(home, runtime.Always); text != "" && !options.json {
		fmt.Fprintln(stderr, text)
	}
	loop := runtime.Prepare(main, role, model)
	active := writerSkills(role.Access, runtime.Always)
	if options.resumeID != "" {
		active = loggedSkills(log.Path) // it keeps the instructions it logged
	}
	if options.resumeID == "" {
		started := map[string]any{"cwd": runtime.Root, "work_root": runtime.WorkRoot, "mode": runtime.Context.Mode, "workspace": runtime.Context.WorkspaceName, "repo": options.repo, "provider": conn.ProviderOf(model.Model), "model": model.Model, "effort": model.Effort, "role": role.Name, "role_origin": role.Origin, "access": role.Access, "skills": role.Skills, "always_skills": active, "limits": runtime.Limits, "team": team.Name, "instructions": loop.Instructions, "tools": loop.Tools, "budget": options.budget}
		if options.model != "" { // a resumed session keeps it for the roles without a model
			started["session_model"], started["session_effort"] = sessionModel.Model, sessionModel.Effort
		}
		if log.Append("session_started", 0, started) != nil ||
			log.Append("context_loaded", 0, runtime.Context) != nil {
			return fail(1, "error: agent-session-write-failed")
		}
	}
	if !options.json {
		loop.OnText = func(delta string) error { _, err := io.WriteString(stdout, delta); return err }
		runtime.Notice = func(message string) { fmt.Fprintln(stderr, message) }
	}
	return &agentRun{session: &harnessagent.Session{Loop: loop, Log: log}, runtime: runtime, role: role.Name, team: team, ceo: ceoRun, models: catalog, active: active}, 0
}

// agentWorkRoot is where .cerne/roles and .agents/skills live: the workspace root inside a Cerne workspace (FR-003).
// approvalQuestion shows what a tool wants to do and asks whether it may.
func approvalQuestion(agent harnessagent.Agent, name string, arguments []byte, cwd string) (string, tui.Choice) {
	var input map[string]any
	_ = json.Unmarshal(arguments, &input)
	text := fmt.Sprintf("[%s · level %d] ", agent.Role, agent.Depth)
	if name == "web_fetch" {
		title := text + fmt.Sprintf("Allow reading %v?", input["host"])
		return title + " [y/N]: ", tui.Choice{Title: title, Options: []tui.Option{{Key: "y", Label: "Yes"}, {Key: "n", Label: "No"}}} // a yes holds for the session
	}
	if name == "shell" {
		seconds, _ := input["timeout_seconds"].(float64)
		if seconds <= 0 {
			seconds = 120
		}
		text += fmt.Sprintf("Shell in %s: %v (timeout: %v seconds)\n", cwd, input["command"], min(seconds, 600)) // as RunShell clamps it
	} else if name == "edit_file" {
		text += fmt.Sprintf("\n--- %v\n+++ %v\n@@\n-%v\n+%v\n", input["path"], input["path"], input["old_text"], input["new_text"])
	}
	return text + "Approve? [y] yes, [a] allow for this session, [n] no: ", tui.Choice{Title: strings.TrimRight(text, "\n"), Options: []tui.Option{{Key: "y", Label: "Yes"}, {Key: "a", Label: "Yes, for this session"}, {Key: "n", Label: "No"}}}
}

func approvalAnswer(answer string) (string, string) {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y":
		return "approved", "user"
	case "a":
		return "approved_for_session", "user"
	}
	return "refused", "user"
}

func agentContextExit(err error) int {
	switch err {
	case wsctx.ErrRepoUnknown:
		return 3
	case wsctx.ErrNoWorkspace:
		return 2
	}
	return 1
}

func agentWorkRoot(context wsctx.Result) string {
	if context.Mode == "workspace" && context.Root != "" {
		return context.Root
	}
	return context.CWD
}

// ceoProposed is runAgentTurn's answer when the CEO ended its turn with a proposal: the caller settles it.
const ceoProposed = -1

func runAgentTurn(ctx context.Context, run *agentRun, options agentOptions, stdout, stderr io.Writer) int {
	if run.ceo != nil {
		run.ceo.proposed = false
		if err := run.ceo.overBudget(); err != nil { // FR-024: --budget limits the whole conversation
			newCommandOutput(stdout, stderr, outputOptions{JSON: options.json}).Error("agent-budget-exhausted", "error: "+strings.TrimPrefix(err.Error(), "agent-budget-exhausted: "), "start a new session with a larger --budget")
			return 2
		}
	}
	result, status, err := run.session.Turn(ctx, options.prompt)
	if run.ceo != nil && run.ceo.proposed && status == "completed" {
		if !options.json {
			fmt.Fprintln(stdout)
		}
		return ceoProposed
	}
	code, errorCode, hint := 0, "", ""
	switch status {
	case "interrupted":
		code = 130
	case "failed":
		errorCode = harnessagent.ErrorCode(err)
		code, hint = agentFailureExit(errorCode, err)
	}
	if options.json {
		total, failed, usage := run.runtime.Subagents()
		usage.Add(result.Usage)
		value := map[string]any{"schema_version": 1, "status": status, "session_id": run.session.Log.ID, "model": run.session.Loop.Model, "effort": run.session.Loop.Effort, "role": run.role, "final_text": result.Text, "steps": result.Steps, "tool_calls": map[string]int{"total": result.ToolCalls, "refused": result.Rejected, "failed": result.Failed}, "subagents": map[string]int{"total": total, "failed": failed}, "usage": usage}
		if run.ceo != nil {
			value["mode"] = "answer"
		}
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

// agentFailureExit gives the exit code and hint for an error code (contracts of specs 035 and 040).
func agentFailureExit(errorCode string, err error) (int, string) {
	var connErr *conn.Error
	if errors.As(err, &connErr) && connErr.Provider != "" && connErr.Provider != "chatgpt" {
		switch errorCode {
		case "agent-login-required", "agent-not-connected":
			return 4, "Run cerne agent connect " + connErr.Provider
		case "agent-usage-limit", "agent-service-unavailable", "agent-network-error", "agent-stream-interrupted":
			return 6, ""
		}
	}
	switch errorCode {
	case "agent-not-connected":
		return 4, "Run cerne agent login"
	case "agent-usage-limit", "agent-service-unavailable":
		return 6, "Manage usage: https://chatgpt.com/settings/usage"
	case "agent-network-error", "agent-stream-interrupted":
		return 6, ""
	case "agent-login-required":
		return 4, "Run cerne agent login"
	case "agent-plan-not-eligible":
		return 4, ""
	case "agent-role-without-model":
		return 2, noModelHint(err)
	default:
		return 1, ""
	}
}

func runAgentInteractive(stdout, stderr io.Writer, home string, args []string) int {
	options, code := parseAgentOptions(args, stderr)
	if code != 0 {
		return code
	}
	if options.resumeID != "" {
		if code, handled := resumeAgentTeam(home, options, stdout, stderr); handled {
			return code
		}
	}
	if options.flow != "" || options.resumeID != "" && agentFlowSession(home, options.resumeID) {
		return runAgentFlow(home, options, stdout, stderr)
	}
	signals, stopSignals := processSignals()
	defer stopSignals()
	var run *agentRun
	// Before the session opens, the skills are the ones a session started here would see.
	startRoot := sync.OnceValue(func() string {
		contextResult, err := agentContext(context.Background(), mustCWD(), options.repo)
		if err != nil {
			contextResult = wsctx.Result{Mode: "generic", CWD: mustCWD()} // opening the session reports it
		}
		return agentWorkRoot(contextResult)
	})
	skillDirs := func() []string {
		if run != nil {
			return skills.Dirs(run.runtime.WorkRoot, home)
		}
		return skills.Dirs(startRoot(), home)
	}
	active := func() []string {
		if run != nil {
			return run.active
		}
		return upcomingSkills(home, options, startRoot(), skillDirs())
	}
	var console agentConsole
	var screen *tui.Screen
	realErr := stderr // where the session line goes after the view closes
	if useScreen(options, true, setupIsTerminal(stdout), os.Getenv("TERM")) {
		screen = tui.New(tui.Options{Interrupt: signals.Interrupt, Commands: slices.Concat(agentCommands, skillCommands(skillDirs()))}, os.Stdin, stdout)
		screen.Start()
		go func() { <-signals.Done(); screen.Close() }() // a second Ctrl-C ends the screen, as it ends the command
		console, stdout, stderr = screen, screen, screen
	} else {
		console = newTextConsole(setupInput(), stderr) // only one reader may own the input
	}
	lines := console.Lines()
	turn := context.Background()
	approve := func(agent harnessagent.Agent, name string, arguments []byte, cwd string) (string, string) {
		question, choice := approvalQuestion(agent, name, arguments, cwd)
		answer, ok := console.Ask(turn, question, choice)
		if !ok {
			return "refused", "user" // Ctrl-C at the question refuses and the turn stops
		}
		return approvalAnswer(answer)
	}
	ask := func(ctx context.Context, question string, choice tui.Choice) (string, bool) {
		return console.Ask(ctx, question, choice)
	}
	defer func() {
		if run != nil {
			run.session.Close()
		}
	}()
	if screen != nil {
		defer func() {
			_ = screen.Close() // the conversation stays in the terminal's scrollback
			if run != nil {
				fmt.Fprintf(realErr, "Session %s · resume with: cerne agent --resume %s\n", run.session.Log.ID, run.session.Log.ID)
			}
		}()
	}
	open := func() int {
		var code int
		turn = signals.Operation() // the model question waits for the person
		if run, code = openAgentSession(turn, home, options, stdout, stderr, approve, ask); code != 0 || screen == nil {
			return code
		}
		events, _, _ := session.Read(run.session.Log.Path)
		screen.Replay(events)
		run.session.Log.Observe(screen.Event)
		run.session.Loop.OnText = func(delta string) error { screen.Text(delta); return nil }
		run.runtime.Notice = nil // the view shows subagents from their events (FR-004)
		return 0
	}
	if options.approvePlan {
		if code = open(); code != 0 {
			return code
		}
		turn = signals.Operation()
		withInput := options
		withInput.input = &lineReader{lines: lines}
		code, _, ran := settleProposal(turn, run, home, withInput, nil, stdout, stderr)
		if !ran {
			fmt.Fprintln(stderr, "error: no proposal of this session waits for approval")
			return 2
		}
		return code
	}
	// busy runs a command that may wait for a provider: the view shows it, and Esc cancels only the command.
	busy := func(work func(ctx context.Context)) {
		ctx := signals.Operation()
		if screen != nil {
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			defer cancel()
			previous := screen.SetInterrupt(func(exit bool) {
				cancel()
				if exit {
					signals.Interrupt(true)
				}
			})
			defer screen.SetInterrupt(previous)
			screen.Busy("Talking to the provider")
			defer screen.Busy("")
		}
		work(ctx)
	}
	connect := func() {
		busy(func(ctx context.Context) { connectInChat(ctx, home, nil, &options, ask, stderr) })
	}
	if !agentConnected(home) { // FR-013: nothing works before a connection, so start there
		fmt.Fprintln(stderr, "No provider is connected yet.")
		connect()
	}
	var typed skillInput
	for {
		if code := signals.ExitCode(); code != 0 {
			return code
		}
		if screen == nil {
			fmt.Fprint(stderr, "> ")
		} else {
			screen.Idle()
		}
		line, ok := <-lines
		if !ok {
			return signals.ExitCode()
		}
		line = strings.TrimSpace(line)
		if line == "/exit" {
			return 0
		}
		if line == "" {
			continue
		}
		if isAgentCommand(line) {
			if screen != nil {
				screen.Command(line)
			}
			var result chatCommand
			command := func(ctx context.Context) {
				result = runChatCommand(ctx, line, home, run, &options, screen, skillDirs, ask, stderr, realErr)
			}
			if name, _ := firstWord(line); name == "/connect" || name == "/agents" || name == "/model" {
				busy(command)
			} else {
				command(signals.Operation())
			}
			switch result {
			case commandDone:
				continue
			case commandClosed:
				run.session.Close()
				run = nil
				continue
			case commandResume:
				if run != nil {
					run.session.Close()
					run = nil
				}
				if open() != 0 { // the error is printed; the conversation goes on without a session
					options.resumeID = ""
				}
				continue
			}
		}
		if unknownCommand.MatchString(line) { // a typo like /modle must not reach the model as a message
			if screen != nil && !isAgentCommand(line) {
				screen.Command(line)
			}
			fmt.Fprintf(stderr, "Unknown command %s. /help lists the commands.\n", line)
			continue
		}
		skill, text, notice := typed.message(line, skillDirs(), active())
		if notice != "" {
			if screen != nil && text == "" {
				screen.Command(line)
			}
			fmt.Fprintln(stderr, notice)
			if text == "" {
				continue
			}
		}
		// The session opens with the first message, so an empty visit leaves no log behind.
		if run == nil {
			if !agentConnected(home) {
				connect()
				if !agentConnected(home) {
					fmt.Fprintln(stderr, "The message was not sent: no provider is connected. Use /connect.")
					continue
				}
			}
			if code = open(); code == modelNotChosen {
				fmt.Fprintln(stderr, "The message was not sent.")
				continue
			} else if code == 4 { // the login ended, or --model is of a provider without a key
				fmt.Fprintln(stderr, "The message was not sent. Use /connect.")
				continue
			} else if code != 0 {
				return code
			}
			options.main = rolemodels.Binding{} // it was for this session only
		}
		run.session.Loop.Skill, options.prompt = skill, text
		for options.prompt != "" {
			turn = signals.Operation()
			code := runAgentTurn(turn, run, options, stdout, stderr)
			options.prompt = ""
			if code == ceoProposed {
				ask := func(question string, choice tui.Choice) (string, bool) { return console.Ask(turn, question, choice) }
				withInput := options
				withInput.input = &lineReader{lines: lines}
				var next string
				var ran bool
				code, next, ran = settleProposal(turn, run, home, withInput, ask, stdout, stderr)
				if ran && next == "" && run.session.Log.Closed() {
					return code // a flow took the session over and finished
				}
				options.prompt = next // an adjustment goes straight back to the CEO
				if code != 130 {
					code = 0
				}
			}
			if code != 0 {
				if code == 130 && signals.ExitCode() == 0 {
					fmt.Fprintln(stderr, "Interrupted turn")
					break
				}
				if exit := signals.ExitCode(); exit != 0 {
					return exit
				}
				// The error is already shown; a model that fails must not close the conversation.
				fmt.Fprintln(stderr, "The conversation is still open: send the message again, or choose another model with /agents or /model SLUG.")
				break
			}
		}
	}
}

// unknownCommand is a single word after a slash; a path such as /tmp/x or a sentence goes to the agent.
var unknownCommand = regexp.MustCompile(`^/[A-Za-z-]+$`)

var mustCWD = func() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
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

func nonNilStrings(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
