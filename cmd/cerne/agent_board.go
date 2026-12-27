package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	harnessagent "github.com/WilliamSampaio/cerne-cli/internal/harness/agent"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/board"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/dispatch"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/flows"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tui"
	"github.com/WilliamSampaio/cerne-cli/internal/prompt"
)

// agentFlowSession says whether a session ran a flow, so --resume continues it.
func agentFlowSession(home, id string) bool {
	events, _, err := session.Read(filepath.Join(openai.NewStore(home).Root, "sessions", id+".jsonl"))
	return err == nil && board.Project(events).Started
}

// runAgentFlow starts --flow or resumes a flow session (spec 038, contracts/cli.md).
func runAgentFlow(home string, options agentOptions, stdout, stderr io.Writer) int {
	terminal := setupInputIsTerminal()
	input := setupInput()
	if options.input != nil {
		input = options.input // a CEO conversation hands its reader over
	}
	var flow flows.Flow
	var bindings map[string]string
	budget := 0
	if options.resumeID == "" {
		contextResult, err := agentContext(context.Background(), mustCWD(), options.repo)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return agentContextExit(err)
		}
		workRoot, root := agentWorkRoot(contextResult), openai.NewStore(home).Root
		set := flows.Load(workRoot, filepath.Join(root, "flows"))
		var ok bool
		if flow, ok = set.Find(options.flow); !ok {
			if problem, invalid := set.Rejected(options.flow); invalid {
				fmt.Fprintf(stderr, "error: %s: %s\n", problem.Code, problem.Message)
				return 2
			}
			fmt.Fprintf(stderr, "error: agent-flow-not-found: no flow named %s; run cerne agent flows\n", options.flow)
			return 3
		}
		for _, id := range options.approve {
			if step, ok := flow.Step(id); !ok || step.Approval != "user" {
				fmt.Fprintf(stderr, "error: --approve %s: the flow has no step %s that waits for approval\n", id, id)
				return 2
			}
		}
		teamSet := loadAgentTeams(workRoot, home, roles.Load(workRoot, filepath.Join(root, "roles")))
		var code int
		if bindings, code = resolveFlowTeams(flow, teamSet, home, terminal, stderr, nil); code != 0 {
			return code
		}
		options.needs = teamRoles(findTeams(teamSet, slices.Sorted(maps.Values(bindings))))
		budget = flow.Limits.Budget
		if options.budget > 0 {
			budget = options.budget // explicit, so it may also be larger than the flow's
		}
		if budget == 0 {
			fmt.Fprintln(stderr, "warning: the flow has no token budget; it runs until it finishes")
		}
	}
	signals, stopSignals := processSignals()
	defer stopSignals()
	ctx := signals.Operation()
	// stderr arrives wrapped, so the terminal check looks at the real one.
	screen, _ := stderr.(*tui.Screen) // a conversation on the full screen hands it over (spec 043)
	console := newFlowConsole(stderr, terminal && screen == nil && ansiOutput(os.Stderr))
	if screen != nil {
		console.screen = screen
		defer screen.SetInterrupt(screen.SetInterrupt(signals.Interrupt)) // Ctrl-C now stops the flow
	}
	var approve harnessagent.Approver
	if terminal {
		console.listen(input)
		approve = func(agent harnessagent.Agent, name string, arguments []byte, cwd string) (string, string) {
			for {
				question, choice := approvalQuestion(agent, name, arguments, cwd)
				answer, ok := console.ask(ctx, question, choice)
				if !ok {
					return "refused", "user"
				}
				if slices.Contains([]string{"", "y", "a", "n"}, strings.ToLower(answer)) {
					return approvalAnswer(answer)
				}
				console.command(answer) // a command or a message typed while the question was open, then ask again
				if answer == "/stop" {
					return "refused", "user"
				}
			}
		}
	}
	var ask agentAsk
	if terminal {
		ask = console.ask
	}
	run, code := openAgentSession(ctx, home, options, stdout, stderr, approve, ask)
	if code == modelNotChosen {
		return 2
	}
	if code != 0 {
		return code
	}
	defer run.session.Close()
	run.runtime.Notice = nil // the board shows the progress
	if screen != nil {
		run.session.Log.Observe(screen.Event) // the flow reopened the session: its events reach the panel from here on
	}
	log := run.session.Log
	if options.resumeID == "" {
		data := map[string]any{"flow": flow.Name, "version": flow.Version, "origin": flow.Origin, "definition": flow, "goal": options.prompt, "bindings": bindings, "limits": flows.Limits{Returns: flow.Limits.Returns, Budget: budget}, "approved_steps": nonEmpty(options.approve)}
		if log.Append("flow_started", 0, data) != nil {
			fmt.Fprintln(stderr, "error: agent-session-write-failed")
			return 1
		}
	}
	events, _, err := session.Read(log.Path)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	started := board.Project(events)
	if started.Finished == "" { // a new flow was checked before its session opened; a resumed one is checked here
		if err := run.runtime.RequireModels(ctx, teamRoles(findTeams(run.runtime.Teams, slices.Sorted(maps.Values(started.Bindings))))...); err != nil {
			errorCode := harnessagent.ErrorCode(err)
			code, hint := agentFailureExit(errorCode, err)
			newCommandOutput(stdout, stderr, outputOptions{JSON: options.json}).Error(errorCode, "error: "+errorCode+": "+safeAgentError(err), hint)
			return code
		}
	}
	access := func(name string) string { role, _ := run.runtime.Roles.Find(name); return role.Access }
	runner := &dispatch.Runner{Runtime: run.runtime, Log: log, Teams: run.runtime.Teams, Access: access, Approve: options.approve, OnChange: console.draw, Stop: console.stop,
		Options: dispatch.Options{Write: dispatch.WriteSteps(started.Flow, started.Bindings, run.runtime.Teams, access), RetryInterrupted: options.retryInterrupted}}
	if terminal {
		runner.Ask = console.decide(ctx)
	}
	if run.ceo != nil { // a flow the CEO proposed: it sees failed_twice and blocked first (spec 039, FR-021)
		runner.CEO = run.ceo.consult(stderr, options.json)
		if terminal {
			console.setTalk(run.ceo.talk(ctx, console))
			runner.Settle = func() { run.ceo.busy.Lock(); run.ceo.busy.Unlock() }
		}
	}
	final, err := runner.Run(ctx)
	console.close()
	status := final.Finished
	switch {
	case ctx.Err() != nil:
		status = "interrupted"
	case err != nil:
		newCommandOutput(stdout, stderr, outputOptions{JSON: options.json}).Error(harnessagent.ErrorCode(err), "error: "+safeAgentError(err), "")
		return 1
	case status == "":
		status = "paused"
	}
	events, _, _ = session.Read(log.Path)
	extra := ceoExtras(events)
	// FR-023; a pause in text already has the CEO's recommendation (T022).
	if extra != nil && run.ceo != nil && status != "interrupted" && (status != "paused" || options.json) {
		extra["summary"] = run.ceo.summarize(ctx, final, status)
	}
	return reportFlow(stdout, stderr, options.json, log.ID, status, final, extra)
}

// resolveFlowTeams settles each capability's team; on a terminal the person chooses among candidates and the choice
// is saved (FR-006).
// proposed are a CEO proposal's bindings: used for this flow only, never saved (spec 039).
func resolveFlowTeams(flow flows.Flow, set teams.Set, home string, terminal bool, stderr io.Writer, proposed map[string]string) (map[string]string, int) {
	path := agentBindingsPath(home)
	saved, err := flows.ReadBindings(path)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return nil, 1
	}
	use := map[string]string{}
	for k, v := range saved {
		use[k] = v
	}
	for k, v := range proposed {
		use[k] = v
	}
	resolution := flows.Resolve(flow, set, use)
	for _, warning := range resolution.Warnings {
		fmt.Fprintln(stderr, "warning:", warning)
	}
	if len(resolution.Missing) > 0 {
		fmt.Fprintf(stderr, "error: no team declares %s; add a team with that capability (see cerne agent teams)\n", strings.Join(resolution.Missing, ", "))
		return nil, 2
	}
	capabilities := make([]string, 0, len(resolution.Choices))
	for capability := range resolution.Choices {
		capabilities = append(capabilities, capability)
	}
	sort.Strings(capabilities)
	if len(capabilities) > 0 && !terminal {
		for _, capability := range capabilities {
			fmt.Fprintf(stderr, "error: several teams declare %s: %s; choose one with cerne agent bind %s TEAM\n", capability, strings.Join(resolution.Choices[capability], ", "), capability)
		}
		return nil, 2
	}
	for _, capability := range capabilities {
		candidates := resolution.Choices[capability]
		options := make([]prompt.Option, len(candidates))
		for i, name := range candidates {
			team, _ := set.Find(name)
			options[i] = prompt.Option{Label: name, Detail: team.Description}
		}
		index, err := prompt.New(setupInput(), stderr, false).Select("Which team does "+capability+"?", options, 0, "Choose a number from the list.")
		if err != nil {
			fmt.Fprintln(stderr, "error: no team chosen for", capability)
			return nil, 130
		}
		resolution.Teams[capability], saved[capability] = candidates[index], candidates[index]
	}
	if len(capabilities) > 0 {
		if err := flows.WriteBindings(path, saved); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return nil, 1
		}
	}
	return resolution.Teams, 0
}

func reportFlow(stdout, stderr io.Writer, jsonOutput bool, sessionID, status string, b board.Board, extra map[string]any) int {
	code := map[string]int{"failed": 1, "paused": 2, "interrupted": 130}[status]
	if jsonOutput {
		tasks := make([]map[string]any, 0, len(b.Tasks))
		for _, task := range b.Tasks {
			tasks = append(tasks, map[string]any{"step": task.Step, "attempt": task.Attempt, "team": task.Team, "status": task.State, "tokens": task.Tokens})
		}
		final := make([]map[string]any, 0, len(b.Final))
		for _, id := range b.Final {
			task := b.Task(id)
			final = append(final, map[string]any{"step": task.Step, "task_id": id, "delivery": task.Delivery})
		}
		value := map[string]any{"schema_version": 1, "status": status, "session_id": sessionID, "flow": b.Flow.Name, "flow_version": b.Flow.Version, "pause": b.Pause, "bindings": b.Bindings, "tasks": tasks, "final": final,
			"usage": map[string]int{"input_tokens": b.Input, "output_tokens": b.Output}, "budget": map[string]int{"limit": b.Limits.Budget, "used": b.Used}}
		for k, v := range extra {
			value[k] = v
		}
		if newCommandOutput(stdout, stderr, outputOptions{JSON: true}).Result(value) != nil {
			return 1
		}
		return code
	}
	fmt.Fprintf(stdout, "\nFlow %s: %s\n", b.Flow.Name, status)
	if status == "paused" {
		fmt.Fprintf(stdout, "%s\nResume with: cerne agent --resume %s\n", pauseText(b), sessionID)
	}
	for _, id := range b.Final {
		task := b.Task(id)
		if task.Delivery == nil {
			continue
		}
		fmt.Fprintf(stdout, "\n%s (%s): %s\n", task.Step, id, task.Delivery.Summary)
		printList(stdout, "Artifacts", task.Delivery.Artifacts)
		printList(stdout, "Open items", task.Delivery.OpenItems)
	}
	if summary, _ := extra["summary"].(string); summary != "" {
		fmt.Fprintf(stdout, "\nceo   %s\n", strings.ReplaceAll(summary, "\n", "\n      "))
	}
	fmt.Fprintf(stdout, "\n%s\n", tokenLine(b))
	return code
}

func printList(out io.Writer, title string, items []string) {
	if len(items) > 0 {
		fmt.Fprintf(out, "%s:\n", title)
		for _, item := range items {
			fmt.Fprintln(out, "- "+item)
		}
	}
}

func tokenLine(b board.Board) string {
	if b.Limits.Budget > 0 {
		return fmt.Sprintf("Tokens: %s of %s", shortTokens(b.Used), shortTokens(b.Limits.Budget))
	}
	return "Tokens: " + shortTokens(b.Used)
}

func shortTokens(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return strconv.Itoa(n)
}

const budgetWarning = "Warning: 80% of the token budget is used."

var pauseReasons = map[string]string{
	"returns_limit":     "was returned as many times as the flow allows",
	"failed_twice":      "failed twice",
	"blocked":           "is blocked",
	"approval":          "waits for your approval",
	"interrupted_write": "was interrupted while it could change files",
}

var choiceLabels = map[string]string{
	"more": "one more return", "accept": "accept it as it is", "stop": "stop the flow", "retry": "try again", "skip": "skip the step",
	"answer": "answer it", "increase": "raise the budget", "approve": "approve", "refuse": "refuse",
}

func pauseText(b board.Board) string {
	if b.Pause == nil {
		return ""
	}
	if b.Pause.Reason == "budget" {
		return fmt.Sprintf("Paused: the token budget ran out (%s).", tokenLine(b))
	}
	text := fmt.Sprintf("Paused: task %s %s.", b.Pause.TaskID, pauseReasons[b.Pause.Reason])
	task := b.Task(b.Pause.TaskID)
	if b.Pause.Reason == "approval" && task != nil {
		for _, input := range task.Inputs { // what the step starts from, such as the plan
			text += "\n" + input
		}
	}
	if task != nil && task.Delivery != nil && task.Delivery.Summary != "" {
		text += "\n" + task.Delivery.Summary
		for _, item := range task.Delivery.OpenItems {
			text += "\n- " + item
		}
	}
	return text
}

// renderBoard draws the board in a few short lines.
func renderBoard(b board.Board) []string {
	goal := strings.ReplaceAll(b.Goal, "\n", " ")
	if len(goal) > 60 {
		goal = goal[:57] + "..." // shortcut: cuts by bytes, so a long accented goal may show a broken last letter
	}
	lines := []string{fmt.Sprintf("Flow %s · %s", b.Flow.Name, goal)}
	for _, task := range b.Tasks {
		state := task.State
		if task.StateReason != "" {
			state += " (" + task.StateReason + ")"
		}
		lines = append(lines, fmt.Sprintf("  %-16s %-18s %-22s %s", task.ID, task.Team, state, shortTokens(task.Tokens)))
	}
	lines = append(lines, tokenLine(b))
	if b.Warned && b.Pause == nil {
		lines = append(lines, budgetWarning)
	}
	if b.Pause != nil {
		lines = append(lines, strings.SplitN(pauseText(b), "\n", 2)[0])
	}
	return append(lines, "Commands: /board, /task STEP, /stop")
}

// flowConsole draws the board on stderr and routes typed lines: to the question waiting for an answer, else to the
// commands /board, /task and /stop.
type flowConsole struct {
	out      io.Writer
	ansi     bool // redraw the board in place
	stop     chan struct{}
	stopOnce sync.Once
	eof      chan struct{}
	askMu    sync.Mutex // one question at a time, also from tasks running at once

	mu      sync.Mutex
	board   board.Board
	drawn   int // lines of the board on screen below the cursor's line; 0 after anything else is written
	states  map[string]string
	paused  string
	warned  bool
	pending chan string
	closed  bool
	talk    func(string) // what is not a command goes to the CEO, when the flow is the CEO's (spec 039, FR-022)
	screen  *tui.Screen  // the full screen: the board goes to its panel and questions to its box (spec 043)
}

func newFlowConsole(out io.Writer, ansi bool) *flowConsole {
	return &flowConsole{out: out, ansi: ansi, stop: make(chan struct{}), eof: make(chan struct{}), states: map[string]string{}}
}

func (c *flowConsole) listen(in io.Reader) {
	go func() {
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			c.mu.Lock()
			c.drawn = 0 // the typed line moved the screen
			pending := c.pending
			c.pending = nil // one line per question; a line typed before the next question is a command
			c.mu.Unlock()
			if pending != nil {
				pending <- line // buffered, never blocks
				continue
			}
			c.command(line)
		}
		c.mu.Lock()
		c.closed = true
		c.mu.Unlock()
		close(c.eof)
	}()
}

func (c *flowConsole) command(line string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.board
	switch {
	case line == "":
	case line == "/board":
		fmt.Fprintln(c.out, strings.Join(renderBoard(b), "\n"))
	case line == "/task":
		fmt.Fprintln(c.out, "Usage: /task STEP, for example /task "+firstStep(b))
	case strings.HasPrefix(line, "/task "):
		fmt.Fprintln(c.out, taskText(b, strings.TrimSpace(strings.TrimPrefix(line, "/task"))))
	case line == "/stop":
		c.stopOnce.Do(func() { close(c.stop) })
		fmt.Fprintln(c.out, "Stopping the flow...")
	case c.talk != nil:
		go c.talk(line) // the CEO answers beside the running tasks
	default:
		fmt.Fprintln(c.out, "Only the CEO's flows take messages. Commands: /board, /task STEP, /stop")
	}
}

func firstStep(b board.Board) string {
	if len(b.Flow.Steps) == 0 {
		return "plan"
	}
	return b.Flow.Steps[0].ID
}

func taskText(b board.Board, step string) string {
	task := b.Latest(step)
	if task == nil {
		return "No task for step " + step + " yet."
	}
	var text strings.Builder
	fmt.Fprintf(&text, "%s · team %s · %s", task.ID, task.Team, task.State)
	if task.StateReason != "" {
		fmt.Fprintf(&text, " (%s)", task.StateReason)
	}
	printList(&text, "\nInputs", task.Inputs)
	if task.Delivery != nil {
		fmt.Fprintf(&text, "\nDelivery: %s\n%s\n", task.Delivery.Status, task.Delivery.Summary)
		printList(&text, "Artifacts", task.Delivery.Artifacts)
		printList(&text, "Open items", task.Delivery.OpenItems)
	}
	return strings.TrimRight(text.String(), "\n")
}

// draw hears every board change: redrawn in place on a terminal, else one line per task or pause change.
func (c *flowConsole) draw(b board.Board) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.board = b
	if c.screen != nil {
		lines := renderBoard(b)
		c.screen.Board(lines[:len(lines)-1]) // the panel needs no command line: the status shows the keys
		return
	}
	if c.ansi {
		if c.pending != nil {
			return // keep a question on screen
		}
		if c.drawn > 0 {
			fmt.Fprintf(c.out, "\x1b[%dA\x1b[J", c.drawn)
		}
		lines := renderBoard(b)
		fmt.Fprintln(c.out, strings.Join(lines, "\n"))
		c.drawn = len(lines)
		return
	}
	for _, task := range b.Tasks {
		if c.states[task.ID] != task.State {
			c.states[task.ID] = task.State
			fmt.Fprintf(c.out, "%s (%s): %s\n", task.ID, task.Team, task.State)
		}
	}
	if b.Warned && !c.warned {
		c.warned = true
		fmt.Fprintln(c.out, budgetWarning)
	}
	if paused := pauseText(b); paused != c.paused {
		c.paused = paused
		if paused != "" {
			fmt.Fprintln(c.out, strings.SplitN(paused, "\n", 2)[0])
		}
	}
}

// ask writes a question and waits for the next typed line; false when input ended or ctx was cancelled.
func (c *flowConsole) ask(ctx context.Context, question string, choice tui.Choice) (string, bool) {
	c.askMu.Lock()
	defer c.askMu.Unlock()
	if c.screen != nil {
		return c.screen.Ask(ctx, question, choice)
	}
	answer := make(chan string, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return "", false
	}
	c.pending, c.drawn = answer, 0
	fmt.Fprint(c.out, question)
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.pending = nil; c.mu.Unlock() }()
	select {
	case line := <-answer:
		return line, true
	case <-c.eof:
		return "", false
	case <-ctx.Done():
		fmt.Fprintln(c.out)
		return "", false
	}
}

// decide asks the person to answer a pause with numbered options (contracts/cli.md, Pausa).
func (c *flowConsole) decide(ctx context.Context) func(board.Board) (board.Decision, bool) {
	return func(b board.Board) (board.Decision, bool) {
		choices := dispatch.Choices[b.Pause.Reason]
		var question strings.Builder
		fmt.Fprintf(&question, "\n%s\n", pauseText(b))
		for i, choice := range choices {
			fmt.Fprintf(&question, "  %d) %s\n", i+1, choiceLabels[choice])
		}
		question.WriteString("Choose: ")
		menu := tui.Choice{Title: pauseText(b)}
		for i, choice := range choices {
			menu.Options = append(menu.Options, tui.Option{Key: strconv.Itoa(i + 1), Label: choiceLabels[choice]})
		}
		again := fmt.Sprintf("Type a number from 1 to %d: ", len(choices))
		for asked := question.String(); ; asked = again {
			line, ok := c.ask(ctx, asked, menu)
			if !ok {
				return board.Decision{}, false
			}
			choice := ""
			if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(choices) {
				choice = choices[n-1]
			} else if line == "/stop" {
				choice = "stop"
				if !slices.Contains(choices, choice) {
					choice = "refuse"
				}
			} else if line == "/board" {
				c.command(line)
				continue
			}
			if choice == "" {
				continue
			}
			decision := board.Decision{Reason: b.Pause.Reason, Choice: choice, Source: "user", TaskID: b.Pause.TaskID}
			switch choice {
			case "answer":
				value, ok := c.ask(ctx, "Your answer: ", tui.Choice{})
				if !ok {
					return board.Decision{}, false
				}
				if value == "" {
					continue
				}
				decision.Value = value
			case "increase":
				value, ok := c.ask(ctx, fmt.Sprintf("New budget in tokens (used %d): ", b.Used), tui.Choice{})
				if !ok {
					return board.Decision{}, false
				}
				if n, err := strconv.Atoi(value); err != nil || n <= b.Used {
					fmt.Fprintln(c.out, "The new budget must be a number larger than what was used.")
					continue
				}
				decision.Value = value
			}
			return decision, true
		}
	}
}

// say prints a message below the board.
func (c *flowConsole) say(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.drawn = 0
	fmt.Fprintln(c.out, text)
}

// setTalk sends typed messages to the CEO.
func (c *flowConsole) setTalk(talk func(string)) {
	c.mu.Lock()
	c.talk = talk
	c.mu.Unlock()
}

// close stops redrawing, so the result prints below the last board.
func (c *flowConsole) close() {
	c.mu.Lock()
	c.ansi, c.drawn = false, 0
	c.mu.Unlock()
}
