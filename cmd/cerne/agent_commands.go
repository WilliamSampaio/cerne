package main

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/rolemodels"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/skills"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tui"
)

// agentCommands are the slash commands of the conversation (spec 043); the view's menu lists them.
var agentCommands = []tui.Command{
	{Name: "/help", Description: "List the commands and the shortcuts"},
	{Name: "/status", Description: "Role, model, folder and session"},
	{Name: "/usage", Description: "Tokens by agent, cache and budget"},
	{Name: "/model", Description: "List the models, or choose one with /model SLUG"},
	{Name: "/agents", Description: "Choose the model and effort of each role"},
	{Name: "/connect", Description: "Connect a provider, change its key or remove it"},
	{Name: "/teams", Description: "List the teams"},
	{Name: "/flows", Description: "List the flows"},
	{Name: "/compact", Description: "Summarize the older conversation before the next message"},
	{Name: "/copy", Description: "Copy the last answer to the clipboard"},
	{Name: "/new", Description: "Start a new session"},
	{Name: "/resume", Description: "List recent sessions, or open one with /resume ID"},
	{Name: "/board", Description: "Show the flow's board (during a flow)"},
	{Name: "/task", Args: "STEP", Description: "Show a step's latest task (during a flow)"},
	{Name: "/stop", Description: "Stop the flow (during a flow)"},
	{Name: "/exit", Description: "Leave; resume later with --resume"},
}

// chatCommand is what the conversation does after a slash command.
type chatCommand int

const (
	commandUnknown chatCommand = iota // not a command of the conversation
	commandDone                       // handled; wait for the next line
	commandClosed                     // the session was closed: the next message opens a new one
	commandResume                     // the session was closed; open options.resumeID now
)

// runChatCommand runs the conversation's slash commands that are not about a flow. run may be nil before the first
// message. out is where the answers go: the view or the terminal.
func runChatCommand(ctx context.Context, line, home string, run *agentRun, options *agentOptions, screen *tui.Screen, skillDirs func() []string, ask agentAsk, out, terminal io.Writer) chatCommand {
	name, argument, _ := strings.Cut(line, " ")
	argument = strings.TrimSpace(argument)
	switch name {
	case "/help":
		for _, c := range agentCommands {
			fmt.Fprintf(out, "%-9s %s\n", strings.TrimSpace(c.Name+" "+c.Args), c.Description)
		}
		for _, c := range skillCommands(skillDirs()) {
			fmt.Fprintf(out, "%-9s %s\n", c.Name, shortDescription(c.Description))
		}
		fmt.Fprintln(out, "Enter sends; \\ then Enter, Alt-Enter or Ctrl-J start a new line; Esc interrupts; Ctrl-C twice exits.")
	case "/status":
		chatStatus(home, run, *options, skillDirs, out)
	case "/usage":
		if run == nil {
			fmt.Fprintln(out, "No session yet: it starts with your first message.")
			break
		}
		chatUsage(run.session.Log.Path, options.budget, out)
	case "/model":
		return chatModel(argument, home, run, options, out)
	case "/agents":
		chatAgents(ctx, home, run, options, ask, out)
	case "/connect":
		connectInChat(ctx, home, run, options, ask, out)
	case "/teams":
		runAgentTeams(nil, out, out, home)
	case "/flows":
		runAgentFlows(nil, out, out, home)
	case "/compact":
		if run == nil {
			fmt.Fprintln(out, "No session yet: there is nothing to compact.")
			break
		}
		events, _, err := session.Read(run.session.Log.Path)
		if err != nil || !harnessagent.Compactable(session.Project(events).Items) {
			fmt.Fprintln(out, "The conversation is still short: nothing to compact yet.")
			break
		}
		run.session.Loop.CompactNow = true
		fmt.Fprintln(out, "The older conversation will be summarized before your next message.")
	case "/copy":
		answer := ""
		if run != nil {
			answer = lastAnswer(run.session.Log.Path)
		}
		if answer == "" {
			fmt.Fprintln(out, "There is no answer to copy yet.")
			break
		}
		if screen != nil {
			screen.Copy(answer)
		} else {
			fmt.Fprintf(terminal, "\x1b]52;c;%s\a", base64.StdEncoding.EncodeToString([]byte(answer))) // OSC 52
		}
		fmt.Fprintln(out, "Copied the last answer (the terminal must allow clipboard access).")
	case "/new":
		options.resumeID = ""
		if run == nil {
			fmt.Fprintln(out, "No session yet: your first message starts one.")
			return commandDone
		}
		fmt.Fprintf(out, "Session %s closed; resume it with /resume %s. Your next message starts a new one.\n", run.session.Log.ID, run.session.Log.ID)
		return commandClosed
	case "/resume":
		if argument == "" {
			runAgentSessions([]string{"--limit", "10"}, out, out, home)
			fmt.Fprintln(out, "Open one with /resume ID.")
			return commandDone
		}
		if run != nil && run.session.Log.ID == argument {
			fmt.Fprintln(out, "That is the open session.")
			return commandDone
		}
		if kind := sessionKind(home, argument); kind != "chat" {
			fmt.Fprintf(out, "Session %s %s. Resume it with: cerne agent --resume %s\n", argument, kind, argument)
			return commandDone
		}
		options.resumeID = argument
		return commandResume
	default:
		return commandUnknown
	}
	return commandDone
}

// sessionKind is "chat" for a conversation /resume can open, or why it cannot.
func sessionKind(home, id string) string {
	events, _, err := session.Read(filepath.Join(openai.NewStore(home).Root, "sessions", id+".jsonl"))
	if err != nil || len(events) == 0 {
		return "was not found"
	}
	var started struct{ Team string }
	_ = json.Unmarshal(events[0].Data, &started)
	if started.Team != "" || agentFlowSession(home, id) {
		return "runs a team or a flow"
	}
	return "chat"
}

func chatStatus(home string, run *agentRun, options agentOptions, skillDirs func() []string, out io.Writer) {
	if run == nil {
		fmt.Fprintf(out, "No session yet: it starts with your first message.\nModel: %s\n", describeModel(pendingModel(home, options)))
		always, _ := skills.LoadActive(agentSkillsPath(home), skillDirs()) // opening the session warns
		if text := alwaysText(home, always); text != "" {
			fmt.Fprintln(out, text)
		}
		return
	}
	events, _, _ := session.Read(run.session.Log.Path)
	var started struct {
		CWD, Repo, Workspace, Access string
	}
	if len(events) > 0 {
		_ = json.Unmarshal(events[0].Data, &started)
	}
	model := run.session.Loop.Model
	fmt.Fprintf(out, "Session: %s\nRole: %s (%s)\nModel: %s (%s)\nEffort: %s\nFolder: %s\n", run.session.Log.ID, run.role, started.Access, model, conn.ProviderOf(model), run.session.Loop.Effort, started.CWD)
	if started.Repo != "" || started.Workspace != "" {
		fmt.Fprintf(out, "Workspace: %s · repository: %s\n", started.Workspace, started.Repo)
	}
	if text := alwaysText(home, run.runtime.Always); text != "" {
		fmt.Fprintln(out, text)
	}
	// A resumed conversation keeps the skills it started with, whatever the person chose since.
	if started.Access == "write" && !slices.Equal(run.active, writerSkills("write", run.runtime.Always)) {
		fmt.Fprintf(out, "Always-active skills in this conversation, from when it started: %s\n", cmp.Or(strings.Join(run.active, ", "), "none"))
	}
}

// pendingModel is what the first message will use: /model, --model or the role's own; empty when it will be asked.
func pendingModel(home string, options agentOptions) rolemodels.Binding {
	if options.main.Model != "" {
		return options.main
	}
	if options.model != "" {
		return rolemodels.Binding{Model: options.model, Effort: cmp.Or(options.effort, rolemodels.DefaultEffort)}
	}
	saved, _ := rolemodels.Load(rolemodels.Path(home))
	return saved[cmp.Or(options.role, "assistant")]
}

func describeModel(binding rolemodels.Binding) string {
	if binding.Model == "" {
		return "none yet; choose one with /agents"
	}
	return binding.String()
}

// chatUsage sums the session's tokens by agent role, as the log has them.
func chatUsage(path string, budget int, out io.Writer) {
	events, _, err := session.Read(path)
	if err != nil {
		fmt.Fprintln(out, "error:", err)
		return
	}
	role := map[string]string{}
	byRole := map[string]int{}
	var total conn.Usage
	for _, event := range events {
		var data struct {
			Role  string
			Usage conn.Usage
		}
		_ = json.Unmarshal(event.Data, &data)
		agent := event.Agent
		if agent == "" {
			agent = "main"
		}
		switch event.Type {
		case "session_started", "subagent_started":
			role[agent] = data.Role
		case "model_response":
			total.Add(data.Usage)
			byRole[role[agent]] += data.Usage.InputTokens + data.Usage.OutputTokens
		}
	}
	all := total.InputTokens + total.OutputTokens
	fmt.Fprintf(out, "Tokens: %d (input %d, of which %d from the cache; output %d)\n", all, total.InputTokens, total.CacheReadTokens, total.OutputTokens)
	names := make([]string, 0, len(byRole))
	for name := range byRole {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return byRole[names[i]] > byRole[names[j]] })
	for _, name := range names {
		fmt.Fprintf(out, "  %-14s %d\n", name, byRole[name])
	}
	if budget > 0 {
		fmt.Fprintf(out, "Budget: %d of %d tokens\n", all, budget)
	}
}

// chatModel lists the models, or makes argument the main agent's model from the next message on. The effort stays when
// the new model offers it.
func chatModel(argument, home string, run *agentRun, options *agentOptions, out io.Writer) chatCommand {
	current := pendingModel(home, *options)
	if run != nil {
		current = rolemodels.Binding{Model: run.session.Loop.Model, Effort: run.session.Loop.Effort}
	}
	if argument == "" {
		runAgentModels(nil, out, out, home)
		fmt.Fprintf(out, "In use: %s. Choose another with /model SLUG, for this session only; /agents saves it for the role.\n", describeModel(current))
		return commandDone
	}
	var catalog *modelCatalog
	if run != nil {
		catalog = run.models
		catalog.refresh()
	} else {
		client, _, err := agentRouter(context.Background(), home)
		if err != nil {
			fmt.Fprintln(out, "error:", err)
			return commandDone
		}
		catalog = newModelCatalog(home, client, rolemodels.Binding{})
	}
	if _, ok := catalog.find(argument); !ok {
		fmt.Fprintf(out, "error: model %s is not offered by a connected provider; /model lists them\n", argument)
		return commandDone
	}
	chosen := rolemodels.Binding{Model: argument, Effort: cmp.Or(current.Effort, rolemodels.DefaultEffort)}
	if catalog.refusesEffort(argument, chosen.Effort) {
		fmt.Fprintf(out, "%s is not known to take effort %s: it runs with its default.\n", argument, chosen.Effort)
		chosen.Effort = rolemodels.DefaultEffort
	}
	if run == nil {
		options.main = chosen
		fmt.Fprintf(out, "Model: %s, from your first message.\n", argument)
		return commandDone
	}
	changeMainModel(run, chosen, out)
	return commandDone
}

// lastAnswer is the main agent's last message in the log.
func lastAnswer(path string) string {
	events, _, _ := session.Read(path)
	answer := ""
	for _, event := range events {
		if event.Type != "model_response" || event.Agent != "" && event.Agent != "main" {
			continue
		}
		var data struct {
			Items []struct{ Type, Text string }
		}
		_ = json.Unmarshal(event.Data, &data)
		for _, item := range data.Items {
			if item.Type == "message" && item.Text != "" {
				answer = item.Text
			}
		}
	}
	return answer
}
