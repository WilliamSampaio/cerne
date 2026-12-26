package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

type harness struct {
	m           model
	sent        []string
	interrupted int
	answer      string
}

func newHarness() *harness {
	h := &harness{}
	h.m = newModel(Options{Interrupt: func() { h.interrupted++ }}, func(line string) { h.sent = append(h.sent, line) }, func(a string) { h.answer = a })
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

var enter = tea.KeyPressMsg{Code: tea.KeyEnter}

// TestEnterSendsTheLineAndAPasteStaysOneMessage (spec 043, US1).
func TestEnterSendsTheLineAndAPasteStaysOneMessage(t *testing.T) {
	h := newHarness()
	h.do(enter)
	h.typeText("hi there")
	h.do(enter)
	h.do(tea.PasteMsg{Content: "one\ntwo\nthree"}, enter)
	if len(h.sent) != 2 || h.sent[0] != "hi there" || h.sent[1] != "one\ntwo\nthree" {
		t.Fatalf("sent %q", h.sent)
	}
	if h.m.input.Value() != "" {
		t.Fatalf("input kept %q", h.m.input.Value())
	}
}

// TestConversationShowsTheStreamThenTheLoggedAnswer: streaming text shows at once; the logged answer replaces it.
func TestConversationShowsTheStreamThenTheLoggedAnswer(t *testing.T) {
	h := newHarness()
	h.do(eventMsg(ev("main", "session_started", map[string]any{"role": "assistant"})), eventMsg(ev("main", "user_message", map[string]any{"text": "hi"})), textMsg("Hel"), textMsg("lo"))
	if view := h.m.render(); !strings.Contains(view, "Hello") || !strings.Contains(view, "you") {
		t.Fatalf("stream not shown:\n%s", view)
	}
	h.do(eventMsg(ev("main", "model_response", map[string]any{"items": []any{map[string]any{"type": "message", "text": "Hello"}}, "usage": map[string]any{"input_tokens": 1500, "output_tokens": 20}})))
	view := h.m.render()
	if strings.Count(view, "Hello") != 1 || !strings.Contains(view, "tokens 1.5k") || h.answer != "Hello" {
		t.Fatalf("answer %q view:\n%s", h.answer, view)
	}
	h.do(outputMsg("Proposal rejected.\n"))
	if !strings.Contains(h.m.render(), "Proposal rejected.") {
		t.Fatal("command output not shown")
	}
}

// TestAnOpenQuestionTakesEveryTypedLine (US3, FR-008): answers go to the questions in order, never to the conversation.
func TestAnOpenQuestionTakesEveryTypedLine(t *testing.T) {
	h := newHarness()
	first, second, third := make(chan string, 1), make(chan string, 1), make(chan string, 1)
	h.do(askMsg{text: "[reviewer · level 1] Shell: go test\nApprove? [y] yes, [a] allow for this session, [n] no: ", reply: first}, askMsg{text: "Allow reading example.com? [y/N]: ", reply: second}, askMsg{text: "third", reply: third})
	view := h.m.render()
	if !strings.Contains(view, "Shell: go test") || strings.Contains(view, "example.com") || !strings.Contains(view, "(+2 waiting)") {
		t.Fatalf("box:\n%s", view)
	}
	h.typeText("n")
	h.do(enter)
	h.do(askDoneMsg{reply: third}) // its asker gave up (Ctrl-C ended the turn)
	h.typeText("y")
	h.do(enter)
	if <-first != "n" || <-second != "y" || len(h.sent) != 0 || len(h.m.asks) != 0 {
		t.Fatalf("sent %q asks %d", h.sent, len(h.m.asks))
	}
}

// TestCtrlCIsTheCommandsInterrupt (FR-010): the key reaches the command's own interrupt handling.
func TestCtrlCIsTheCommandsInterrupt(t *testing.T) {
	h := newHarness()
	h.do(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if h.interrupted != 1 {
		t.Fatalf("interrupted %d", h.interrupted)
	}
}

func TestASmallWindowAsksToGrow(t *testing.T) {
	h := newHarness()
	h.do(tea.WindowSizeMsg{Width: 30, Height: 8})
	if h.m.render() != "Make the window larger to see the session." {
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

// TestPanelListsAgentsAndOpensTheirDetail (US2): agents appear as their events arrive; Enter opens one, Esc returns.
func TestPanelListsAgentsAndOpensTheirDetail(t *testing.T) {
	h := newHarness()
	for _, e := range sampleEvents() {
		h.do(eventMsg(e))
	}
	h.do(boardMsg{"Flow generic · add retries", "  plan  plan  running  8.0k"})
	view := h.m.render()
	for _, want := range []string{"✓ ", "explorer", "team review", "board", "plan  plan  running"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in:\n%s", want, view)
		}
	}
	if strings.Contains(view, "→ search") {
		t.Fatal("a subagent's work leaked into the conversation")
	}
	rowFits := false // a row keeps its tokens on the same line (tui-design review)
	for _, line := range strings.Split(view, "\n") {
		rowFits = rowFits || strings.Contains(line, "│ ● ceo") && strings.Contains(line, "264")
	}
	if !rowFits || strings.Count(view, "\n")+1 != h.m.height {
		t.Fatalf("panel rows or height wrong:\n%s", view)
	}
	h.do(tea.KeyPressMsg{Code: tea.KeyTab}, tea.KeyPressMsg{Code: tea.KeyDown}, enter)
	if view := h.m.render(); h.m.detail != "a1" || !strings.Contains(view, "→ search func Total") || !strings.Contains(view, "explorer · done") {
		t.Fatalf("detail %q:\n%s", h.m.detail, view)
	}
	h.do(tea.KeyPressMsg{Code: tea.KeyEscape})
	h.typeText("next")
	h.do(enter)
	if h.m.detail != "" || len(h.sent) != 1 || h.sent[0] != "next" {
		t.Fatalf("detail %q sent %q", h.m.detail, h.sent)
	}
}

// TestNarrowWindowShowsThePanelOnTab: under 80 columns the panel replaces the conversation.
func TestNarrowWindowShowsThePanelOnTab(t *testing.T) {
	h := newHarness()
	h.do(eventMsg(ev("main", "session_started", map[string]any{"role": "ceo"})), tea.WindowSizeMsg{Width: 60, Height: 20})
	if strings.Contains(h.m.render(), "│") {
		t.Fatal("panel shown in a narrow window")
	}
	h.do(tea.KeyPressMsg{Code: tea.KeyTab})
	if view := h.m.render(); !strings.Contains(view, "│") || !strings.Contains(view, "● ceo   ") {
		t.Fatalf("panel not shown:\n%s", h.m.render())
	}
}

// TestNewLineKeysKeepOneMessage: Shift-Enter, Alt-Enter and Ctrl-J break the line; Enter sends it all.
func TestNewLineKeysKeepOneMessage(t *testing.T) {
	h := newHarness()
	h.typeText("a")
	h.do(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
	h.typeText("b")
	h.do(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	h.typeText("c")
	h.do(tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	h.typeText("d\\")
	h.do(enter) // a line that ends in \ breaks instead of sending, for terminals without Shift-Enter
	h.typeText("e")
	if len(h.sent) != 0 || h.m.input.Height() != 5 {
		t.Fatalf("sent %q height %d", h.sent, h.m.input.Height())
	}
	h.do(enter)
	if len(h.sent) != 1 || h.sent[0] != "a\nb\nc\nd\ne" {
		t.Fatalf("sent %q", h.sent)
	}
	h.do(tea.WindowSizeMsg{Width: 60, Height: 20})
	if view := h.m.render(); strings.Count(view, "\n")+1 != 20 {
		t.Fatalf("a narrow window wrapped a line:\n%s", view)
	}
}

// TestInputGrowsWithTheText: wrapped text grows the input up to a third of the window, and a long paste is kept whole.
func TestInputGrowsWithTheText(t *testing.T) {
	h := newHarness() // 100x30
	h.do(tea.PasteMsg{Content: strings.Repeat("word ", 50)})
	if got := h.m.input.Height(); got < 3 {
		t.Fatalf("height %d for 250 wrapped columns", got)
	}
	long := strings.Repeat("line\n", 200) + "end"
	h.m.input.Reset()
	h.do(tea.PasteMsg{Content: long})
	if got := h.m.input.Height(); got != 10 {
		t.Fatalf("height %d, want a third of 30", got)
	}
	if view := h.m.render(); strings.Count(view, "\n")+1 != 30 {
		t.Fatalf("the screen grew past the window:\n%s", view)
	}
	h.do(enter)
	if len(h.sent) != 1 || h.sent[0] != long {
		t.Fatalf("paste cut: %d lines", strings.Count(h.sent[0], "\n"))
	}
}
