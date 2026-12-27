package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

type harness struct {
	m           model
	sent        []string
	interrupted int
}

var commands = []Command{{Name: "/board", Description: "Show the board"}, {Name: "/task", Args: "STEP", Description: "Show a step's task"}, {Name: "/exit", Description: "Leave"}}

func newHarness() *harness {
	h := &harness{}
	h.m = newModel(Options{Interrupt: func(bool) { h.interrupted++ }, Commands: commands}, func(line string) { h.sent = append(h.sent, line) })
	h.m.now = func() time.Time { return time.Date(2026, 12, 26, 10, 0, 12, 0, time.UTC) }
	h.do(tea.WindowSizeMsg{Width: 100, Height: 30})
	return h
}

func (h *harness) do(msgs ...tea.Msg) {
	for _, msg := range msgs {
		next, _ := h.m.Update(msg)
		h.m = next.(model)
	}
}

func (h *harness) typeText(text string) {
	for _, r := range text {
		h.do(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (h *harness) height() int { return lipgloss.Height(h.m.render()) }

var enter = tea.KeyPressMsg{Code: tea.KeyEnter}

// TestEnterSendsTheLineAndAPasteStaysOneMessage (spec 043, US1).
func TestEnterSendsTheLineAndAPasteStaysOneMessage(t *testing.T) {
	h := newHarness()
	h.typeText("hello")
	h.do(enter)
	h.do(tea.PasteMsg{Content: "line one\nline two"}, enter)
	if len(h.sent) != 2 || h.sent[0] != "hello" || h.sent[1] != "line one\nline two" {
		t.Fatalf("sent %q", h.sent)
	}
}

// TestTheStreamShowsUntilTheLoggedAnswer: the answer streams in the bottom, then goes to the scrollback.
func TestTheStreamShowsUntilTheLoggedAnswer(t *testing.T) {
	h := newHarness()
	h.do(eventMsg(ev("main", "session_started", map[string]any{"role": "ceo", "model": "m1"})), eventMsg(ev("main", "user_message", map[string]any{"text": "hi"})))
	h.do(textMsg("Hel"), textMsg("lo"))
	view := h.m.render()
	if !strings.Contains(view, "Hello") || !strings.Contains(view, "ceo working…") || !strings.Contains(view, "esc to interrupt") || !strings.Contains(view, "m1") {
		t.Fatalf("stream not shown:\n%s", view)
	}
	h.do(eventMsg(ev("main", "model_response", map[string]any{"items": []any{map[string]any{"type": "message", "text": "Hello"}}})), eventMsg(ev("main", "turn_finished", map[string]any{})))
	if view := h.m.render(); strings.Contains(view, "Hello") || strings.Contains(view, "working") {
		t.Fatalf("the logged answer must leave the bottom:\n%s", view)
	}
}

// TestAQuestionWithOptionsTakesArrowsAndNumbers (T026): typing never reaches the conversation while it is open.
func TestAQuestionWithOptionsTakesArrowsAndNumbers(t *testing.T) {
	h := newHarness()
	first, second := make(chan string, 1), make(chan string, 1)
	choice := Choice{Title: "Shell: go test", Options: []Option{{Key: "y", Label: "Yes"}, {Key: "a", Label: "Yes, for this session"}, {Key: "n", Label: "No"}}}
	h.do(askMsg{choice: choice, reply: first}, askMsg{choice: choice, reply: second})
	if view := h.m.render(); !strings.Contains(view, "❯ 1. Yes") || !strings.Contains(view, "3. No") || !strings.Contains(view, "+1 waiting") {
		t.Fatalf("question:\n%s", view)
	}
	h.typeText("x")
	h.do(tea.KeyPressMsg{Code: tea.KeyDown}, enter)
	h.do(tea.PasteMsg{Content: "pasted"})
	h.typeText("3")
	if len(h.m.asks) == 0 || h.m.input.Value() != "" {
		t.Fatal("a number answered without Enter, or a paste reached the input")
	}
	h.do(enter)
	if a, b := <-first, <-second; a != "a" || b != "n" || len(h.sent) != 0 || h.m.input.Value() != "" {
		t.Fatalf("answers %q %q sent %q input %q", a, b, h.sent, h.m.input.Value())
	}
	free := make(chan string, 1)
	h.do(askMsg{choice: Choice{Title: "What should change?"}, reply: free})
	h.typeText("smaller")
	h.do(enter)
	if got := <-free; got != "smaller" || len(h.sent) != 0 {
		t.Fatalf("typed answer %q sent %q", got, h.sent)
	}
}

// TestEscAndCtrlCInterrupt (T025): both run the command's interrupt while there is work or a question; Esc with
// nothing to stop does nothing.
func TestEscAndCtrlCInterrupt(t *testing.T) {
	h := newHarness()
	h.do(tea.KeyPressMsg{Code: tea.KeyEscape})
	if h.interrupted != 0 {
		t.Fatal("esc interrupted with nothing running")
	}
	h.do(eventMsg(ev("main", "user_message", map[string]any{"text": "go"})), tea.KeyPressMsg{Code: tea.KeyEscape}, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if h.interrupted != 2 {
		t.Fatalf("interrupted %d", h.interrupted)
	}
}

// TestTheSlashMenuCompletesCommands: "/" lists the commands; Enter runs one, or completes one that takes arguments.
func TestTheSlashMenuCompletesCommands(t *testing.T) {
	h := newHarness()
	h.typeText("/")
	if view := h.m.render(); !strings.Contains(view, "/board") || !strings.Contains(view, "Show a step's task") {
		t.Fatalf("menu:\n%s", view)
	}
	h.typeText("t")
	h.do(enter)
	if h.m.input.Value() != "/task " || len(h.sent) != 0 {
		t.Fatalf("input %q sent %q", h.m.input.Value(), h.sent)
	}
	h.m.input.Reset()
	h.typeText("/b")
	h.do(enter)
	if len(h.sent) != 1 || h.sent[0] != "/board" {
		t.Fatalf("sent %q", h.sent)
	}
	h.typeText("/nothing")
	h.do(enter)
	if len(h.sent) != 2 || h.sent[1] != "/nothing" { // the command says it is unknown
		t.Fatalf("sent %q", h.sent)
	}
}

// TestRunningSubagentsShowTheirLastCalls (T024).
func TestRunningSubagentsShowTheirLastCalls(t *testing.T) {
	h := newHarness()
	h.do(eventMsg(ev("main", "team_started", map[string]any{"run": "p-1", "team": "implement-review"})), eventMsg(ev("a1", "subagent_started", map[string]any{"role": "reviewer", "depth": 1, "call_id": "p-1"})))
	for _, command := range []string{"one", "two", "three", "four"} {
		h.do(eventMsg(ev("a1", "model_response", map[string]any{"items": []any{toolCall(command, "shell", map[string]any{"command": command})}})))
	}
	view := h.m.render()
	if !strings.Contains(view, "team implement-review working · reviewer…") || !strings.Contains(view, "⏺ reviewer") || strings.Contains(view, "shell(one)") || !strings.Contains(view, "shell(four)") {
		t.Fatalf("working bottom:\n%s", view)
	}
}

func TestANarrowWindowAsksToGrow(t *testing.T) {
	h := newHarness()
	h.do(tea.WindowSizeMsg{Width: 30, Height: 8})
	if h.m.render() != "Make the window wider to see the session." {
		t.Fatal(h.m.render())
	}
}

func TestQueueKeepsOrder(t *testing.T) {
	q := newQueue[int]()
	stop := make(chan struct{})
	got := make(chan int, 100)
	go q.run(func(v int) bool { got <- v; return true }, stop)
	for i := range 100 {
		q.push(i)
	}
	for i := range 100 {
		if v := <-got; v != i {
			t.Fatalf("got %d want %d", v, i)
		}
	}
	close(stop)
}

// TestNewLineKeysKeepOneMessage: Shift-Enter, Alt-Enter, Ctrl-J and \ then Enter break the line; Enter sends it all.
func TestNewLineKeysKeepOneMessage(t *testing.T) {
	h := newHarness()
	h.typeText("a")
	h.do(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
	h.typeText("b")
	h.do(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	h.typeText("c")
	h.do(tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	h.typeText("d\\")
	h.do(enter)
	h.typeText("e")
	if len(h.sent) != 0 || h.m.input.Height() != 5 {
		t.Fatalf("sent %q height %d", h.sent, h.m.input.Height())
	}
	h.do(enter)
	if len(h.sent) != 1 || h.sent[0] != "a\nb\nc\nd\ne" {
		t.Fatalf("sent %q", h.sent)
	}
}

// TestTheBottomFitsTheWindow: a long input, a long stream and a long question never push the bottom past the window.
func TestTheBottomFitsTheWindow(t *testing.T) {
	h := newHarness() // 100x30
	h.do(tea.PasteMsg{Content: strings.Repeat("line\n", 200) + "end"})
	if got := h.m.input.Height(); got != 10 {
		t.Fatalf("input height %d, want a third of 30", got)
	}
	h.do(eventMsg(ev("main", "user_message", map[string]any{"text": "go"})), textMsg(strings.Repeat("word ", 2000)))
	if got := h.height(); got > 30 {
		t.Fatalf("bottom of %d lines in a window of 30", got)
	}
	h.do(askMsg{choice: Choice{Title: strings.Repeat("diff line\n", 100), Options: []Option{{Key: "y", Label: "Yes"}}}, reply: make(chan string, 1)})
	if view := h.m.render(); !strings.Contains(view, "more lines") {
		t.Fatalf("a long question is not cut:\n%s", view)
	}
}

// TestRenderLinesMarksEachKind: symbols carry the meaning, so nothing is told by color alone (FR-013).
func TestRenderLinesMarksEachKind(t *testing.T) {
	text := renderLines([]Line{{Kind: "you", Text: "hi"}, {Kind: "tool", Text: "read_file(a.go)"}, {Kind: "result", Text: "3 lines"}, {Kind: "ok", Text: "reviewer", Depth: 1}, {Kind: "fail", Text: "explorer failed"}, {Kind: "note", Text: "error: boom"}}, 80)
	text = ansi.Strip(text)
	if strings.Contains(text, "hi ") {
		t.Fatal("a wrapped line keeps its padding")
	}
	for _, want := range []string{"┃", "hi", "⏺ read_file", "(a.go)", "⎿ 3 lines", "    ✓ reviewer", "✗ explorer failed", "error: boom"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
}

// TestPrintedLinesFollowTheColorProfile (T021): with NO_COLOR (the ASCII profile) the scrollback gets no color.
func TestPrintedLinesFollowTheColorProfile(t *testing.T) {
	h := newHarness()
	h.m.profile = colorprofile.ASCII
	msg := h.m.print([]Line{{Kind: "tool", Text: "read_file(a.go)"}})()
	if text := fmt.Sprint(msg); strings.Contains(text, "38;5") || !strings.Contains(text, "read_file") {
		t.Fatalf("%q", text)
	}
}

// TestTheSlashMenuFitsTheWindowWithManySkills (spec 044): the menu scrolls with the highlighted line.
func TestTheSlashMenuFitsTheWindowWithManySkills(t *testing.T) {
	h := newHarness()
	for i := range 40 {
		h.m.options.Commands = append(h.m.options.Commands, Command{Name: fmt.Sprintf("$skill-%02d", i), Args: "TEXT", Description: "one"})
	}
	h.typeText("$")
	if strings.Contains(h.m.render(), "/board") {
		t.Fatal("the $ menu shows commands")
	}
	h.do(tea.KeyPressMsg{Code: tea.KeyUp}) // wraps to the last one
	if view := h.m.render(); !strings.Contains(view, "$skill-39") || h.height() > 30 {
		t.Fatalf("height %d:\n%s", h.height(), view)
	}
}

// TestASkillMessageShowsWhatWasTyped (spec 044): the skill's content stays out of the conversation.
func TestASkillMessageShowsWhatWasTyped(t *testing.T) {
	var s State
	lines := s.Apply(ev("main", "user_message", map[string]any{"text": "hi", "skill": map[string]any{"name": "demo", "content": "body"}}))
	if len(lines) != 1 || lines[0].Text != "$demo hi" {
		t.Fatalf("%+v", lines)
	}
}

// TestALongListFiltersAndMarks (spec 045, T010): typing filters, headers are not answers, space marks, Esc cancels.
func TestALongListFiltersAndMarks(t *testing.T) {
	h := newHarness()
	options := []Option{{Label: "chatgpt", Header: true}}
	for i := range 40 {
		if i == 20 {
			options = append(options, Option{Label: "nvidia", Header: true})
		}
		options = append(options, Option{Key: fmt.Sprint(i + 1), Label: fmt.Sprintf("model-%02d", i)})
	}
	ask := func(choice Choice) chan string {
		reply := make(chan string, 1)
		h.do(askMsg{choice: choice, reply: reply})
		return reply
	}
	list := Choice{Title: "Model", Options: options, Cancel: true}
	one := ask(list)
	if view := h.m.render(); h.height() > 30 || !strings.Contains(view, "❯ model-00") || strings.Contains(view, "model-39") {
		t.Fatalf("list:\n%s", view)
	}
	h.do(tea.KeyPressMsg{Code: tea.KeyUp})
	if view := h.m.render(); !strings.Contains(view, "❯ model-39") {
		t.Fatalf("the highlighted option is out of the window:\n%s", view)
	}
	h.typeText("L-25")
	if view := h.m.render(); !strings.Contains(view, "❯ model-25") || !strings.Contains(view, "nvidia") || strings.Contains(view, "chatgpt") {
		t.Fatalf("filtered:\n%s", view)
	}
	h.do(enter)
	if got := <-one; got != "26" {
		t.Fatalf("answer %q", got)
	}
	none := ask(list)
	h.typeText("zzz")
	h.do(enter)
	if view := h.m.render(); !strings.Contains(view, "nothing matches") {
		t.Fatalf("no match:\n%s", view)
	}
	h.do(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := <-none; got != "" || h.interrupted != 0 {
		t.Fatalf("esc answered %q, interrupted %d", got, h.interrupted)
	}
	list.Multi = true
	space := tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	many := ask(list)
	h.do(space)
	h.typeText("30")
	h.do(space, enter)
	if got := <-many; got != "1,31" {
		t.Fatalf("marked %q", got)
	}
	fewChoice := (Choice{Title: "Roles", Multi: true, Options: []Option{{Label: "h", Header: true}, {Key: "a", Label: "A"}, {Key: "b", Label: "B"}}})
	few := ask(fewChoice)
	if view := h.m.render(); !strings.Contains(view, "Enter takes only the highlighted one") {
		t.Fatalf("nothing marked:\n%s", view)
	}
	h.typeText("2")
	if view := h.m.render(); !strings.Contains(view, "Enter takes the 1 marked") || !strings.Contains(view, "❯ [ ] 1. A") || !strings.Contains(view, "[x] 2. B") {
		t.Fatalf("few:\n%s", view)
	}
	h.do(enter)
	if got := <-few; got != "b" {
		t.Fatalf("marked %q", got)
	}
}

// TestASecretShowsOnlyDots (spec 045, FR-012): typed or pasted, it is in no part of the view and no message.
func TestASecretShowsOnlyDots(t *testing.T) {
	h := newHarness()
	reply := make(chan string, 1)
	h.do(askMsg{choice: Choice{Title: "API key", Secret: true, Cancel: true}, reply: reply})
	h.typeText("/k?y")
	h.do(tea.PasteMsg{Content: "-pasted\n"}, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if view := h.m.render(); strings.Contains(view, "k?y") || strings.Contains(view, "paste") || !strings.Contains(view, strings.Repeat("•", 10)) {
		t.Fatalf("view:\n%s", view)
	}
	h.do(enter)
	if got := <-reply; got != "/k?y-paste" || len(h.sent) != 0 || h.m.input.Value() != "" || len(h.m.secret) != 0 {
		t.Fatalf("answer %q sent %q input %q", got, h.sent, h.m.input.Value())
	}
}

// TestABusyCommandHoldsTheInput (spec 045): the spinner shows, and a key typed or pasted too early goes nowhere.
func TestABusyCommandHoldsTheInput(t *testing.T) {
	h := newHarness()
	h.do(busyMsg("Talking to the provider"))
	h.typeText("nv-key")
	h.do(tea.PasteMsg{Content: "nv-key"}, enter)
	if view := h.m.render(); !strings.Contains(view, "Talking to the provider…") || !strings.Contains(view, "esc to interrupt") || strings.Contains(view, "Type a message") || strings.Contains(view, "nv-key") {
		t.Fatalf("view:\n%s", view)
	}
	reply := make(chan string, 1)
	h.do(askMsg{choice: Choice{Title: "Name"}, reply: reply})
	h.typeText("meu")
	if view := h.m.render(); strings.Contains(view, "Talking") || !strings.Contains(view, "meu") {
		t.Fatalf("view:\n%s", view)
	}
	h.do(enter, tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := <-reply; got != "meu" || h.interrupted != 1 || len(h.sent) != 0 {
		t.Fatalf("answer %q interrupted %d sent %q", got, h.interrupted, h.sent)
	}
	h.do(busyMsg(""))
	h.typeText("hi")
	h.do(enter)
	if len(h.sent) != 1 || h.sent[0] != "hi" || strings.Contains(h.m.render(), "Talking") {
		t.Fatalf("sent %q", h.sent)
	}
}

// TestArrowsRecallWhatWasSent: commands and messages come back in order, the draft is kept, and a key never enters.
func TestArrowsRecallWhatWasSent(t *testing.T) {
	h := newHarness()
	up, down := tea.KeyPressMsg{Code: tea.KeyUp}, tea.KeyPressMsg{Code: tea.KeyDown}
	is := func(want string) {
		t.Helper()
		if got := h.m.input.Value(); got != want {
			t.Fatalf("input %q, want %q", got, want)
		}
	}
	h.do(up)
	is("")
	h.typeText("hello")
	h.do(enter)
	h.typeText("/status")
	h.do(enter)
	reply := make(chan string, 1)
	h.do(askMsg{choice: Choice{Title: "API key", Secret: true}, reply: reply})
	h.typeText("nv-key")
	h.do(enter)
	h.typeText("draft")
	h.do(up)
	is("/status")
	h.do(up)
	is("hello")
	h.do(up)
	is("hello")
	h.do(down, down)
	is("draft")
	h.do(up, enter)
	if len(h.sent) != 3 || h.sent[2] != "/status" {
		t.Fatalf("sent %q", h.sent)
	}
	h.do(tea.PasteMsg{Content: "one\ntwo"}, up)
	is("one\ntwo") // moves inside the text first
	h.do(up)
	is("/status")
}

// TestAWaitShowsTheSpinner: a wait is not a question; keys do nothing, Esc cancels it, and its end closes it.
func TestAWaitShowsTheSpinner(t *testing.T) {
	h := newHarness()
	h.do(busyMsg("Talking to the provider"))
	wait := func() chan string {
		reply := make(chan string, 1)
		h.do(askMsg{choice: Choice{Title: "Asking big", Wait: true, Cancel: true}, reply: reply})
		return reply
	}
	reply := wait()
	h.typeText("x")
	h.do(tea.PasteMsg{Content: "x"}, enter)
	if view := h.m.render(); !strings.Contains(view, "Asking big…") || strings.Contains(view, "Talking") || strings.Contains(view, "╭") || len(reply) != 0 || h.m.input.Value() != "" {
		t.Fatalf("view:\n%s", view)
	}
	h.do(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := <-reply; got != "" || h.interrupted != 0 {
		t.Fatalf("answer %q interrupted %d", got, h.interrupted)
	}
	h.do(askDoneMsg{reply: wait()})
	if view := h.m.render(); strings.Contains(view, "Asking") || !strings.Contains(view, "Talking to the provider…") {
		t.Fatalf("view:\n%s", view)
	}
}

// TestNothingWorksAfterACutSessionOrAnIdleCommand: a log without the end of its turn left the view working forever.
func TestNothingWorksAfterACutSessionOrAnIdleCommand(t *testing.T) {
	cut := []session.Event{ev("main", "user_message", map[string]any{"text": "go"}), ev("a1", "subagent_started", map[string]any{"role": "explorer"})}
	h := newHarness()
	h.do(replayMsg(cut))
	if h.m.working() {
		t.Fatal("working after a replay")
	}
	for _, event := range cut {
		h.do(eventMsg(event))
	}
	if !h.m.working() {
		t.Fatal("live work does not show")
	}
	h.do(idleMsg{})
	if h.m.working() {
		t.Fatal("working while the command waits for the person")
	}
}
