package tui

import (
	"context"
	"io"
	"strings"
	"sync"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

// Options are what the command lends the screen.
type Options struct {
	// Interrupt runs on Ctrl-C: in raw mode the key never becomes a signal, so the command's own interrupt handling
	// (cancel the turn, refuse the open question, a second one exits) stays the single rule.
	Interrupt func()
}

// Screen runs the full-screen view. Every method may be called from any goroutine.
type Screen struct {
	program   *tea.Program
	msgs      *queue[tea.Msg]
	lines     chan string
	done      chan struct{}
	err       error
	mu        sync.Mutex
	last      string // the main agent's last answer, printed after the screen closes
	interrupt func()
}

// New prepares a screen on input and output (the terminal). Start runs it.
func New(options Options, input io.Reader, output io.Writer) *Screen {
	s := &Screen{msgs: newQueue[tea.Msg](), lines: make(chan string), done: make(chan struct{}), interrupt: options.Interrupt}
	typed := newQueue[string]() // typed lines wait in order while the command is busy with a turn
	options.Interrupt = func() {
		s.mu.Lock()
		interrupt := s.interrupt
		s.mu.Unlock()
		if interrupt != nil {
			interrupt()
		}
	}
	m := newModel(options, typed.push, func(answer string) { s.mu.Lock(); s.last = answer; s.mu.Unlock() })
	s.program = tea.NewProgram(m, tea.WithInput(input), tea.WithOutput(output), tea.WithoutSignalHandler())
	go func() {
		typed.run(func(line string) bool {
			select {
			case s.lines <- line:
				return true
			case <-s.done:
				return false
			}
		}, s.done)
		close(s.lines)
	}()
	go s.msgs.run(func(msg tea.Msg) bool { s.program.Send(msg); return true }, s.done)
	return s
}

// Start runs the screen until Close or until the program ends; Lines closes then.
func (s *Screen) Start() {
	go func() {
		_, s.err = s.program.Run()
		close(s.done)
	}()
}

// Lines are the messages and commands the person sends; closed when the screen ends.
func (s *Screen) Lines() <-chan string { return s.lines }

// Ask shows question in its own box and waits for the typed answer; false when ctx ends or the screen closes.
func (s *Screen) Ask(ctx context.Context, question string) (string, bool) {
	reply := make(chan string, 1)
	s.msgs.push(askMsg{text: question, reply: reply})
	select {
	case answer := <-reply:
		return answer, true
	case <-ctx.Done():
		s.msgs.push(askDoneMsg{reply: reply})
		return "", false
	case <-s.done:
		return "", false
	}
}

// Event shows one session event; it never blocks, so the log may call it under its lock.
func (s *Screen) Event(event session.Event) { s.msgs.push(eventMsg(event)) }

// Text shows a streamed piece of the main agent's answer.
func (s *Screen) Text(delta string) { s.msgs.push(textMsg(delta)) }

// Replay applies the events already in the log, as on --resume.
func (s *Screen) Replay(events []session.Event) { s.msgs.push(replayMsg(events)) }

// Board shows the flow board's lines in the side panel.
func (s *Screen) Board(lines []string) { s.msgs.push(boardMsg(lines)) }

// SetInterrupt points Ctrl-C at another interrupt, as when a flow runs with its own; it returns the previous one.
func (s *Screen) SetInterrupt(interrupt func()) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.interrupt
	s.interrupt = interrupt
	return previous
}

// Write shows what the command prints (reports, errors, notices) in the conversation.
func (s *Screen) Write(p []byte) (int, error) {
	s.msgs.push(outputMsg(string(p)))
	return len(p), nil
}

// Close ends the screen and gives the terminal back as it was; it returns the main agent's last answer.
func (s *Screen) Close() (string, error) {
	s.program.Quit()
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last, s.err
}

type (
	askMsg struct {
		text  string
		reply chan string
	}
	askDoneMsg struct{ reply chan string }
	eventMsg   session.Event
	replayMsg  []session.Event
	textMsg    string
	outputMsg  string
	boardMsg   []string
)

// model is the Bubble Tea model. It holds no harness rule: it shows state and hands typed lines on.
type model struct {
	options       Options
	send          func(string)
	state         State
	asks          []askMsg
	width, height int
	input         textarea.Model
	conversation  viewport.Model
	answered      func(string)
	board         []string
	panel         bool   // focus on the agents panel instead of the input
	selected      int    // row of the agents panel
	detail        string // the agent whose detail replaces the conversation; empty for the conversation
}

func newModel(options Options, send, answered func(string)) model {
	input := textarea.New()
	input.ShowLineNumbers = false
	input.SetPromptFunc(2, func(info textarea.PromptInfo) string { // "> " only on the first line, so a message reads as one
		if info.LineNumber == 0 {
			return "> "
		}
		return "  "
	})
	input.DynamicHeight = true      // grows with the wrapped text up to MaxHeight, set by the window in layout
	input.MaxContentHeight = 10_000 // without it the textarea refuses text past MaxHeight lines, cutting a long paste
	input.Focus()
	conversation := viewport.New()
	return model{options: options, send: send, input: input, conversation: conversation, answered: answered, width: 80, height: 24}
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case eventMsg:
		m.state.Apply(session.Event(msg))
	case replayMsg:
		for _, event := range msg {
			m.state.Apply(event)
		}
	case textMsg:
		m.state.Text(string(msg))
	case outputMsg:
		m.state.Output(string(msg))
	case boardMsg:
		m.board = msg
	case askMsg:
		m.asks = append(m.asks, msg)
		m.input.Reset()
	case askDoneMsg:
		for i, ask := range m.asks {
			if ask.reply == msg.reply {
				m.asks = append(m.asks[:i:i], m.asks[i+1:]...)
				break
			}
		}
	case tea.PasteMsg:
		m.input.InsertString(msg.Content) // a paste of many lines stays one message
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			if m.options.Interrupt != nil {
				m.options.Interrupt()
			}
			return m.layout(), nil
		case "tab", "shift+tab":
			m.panel = !m.panel
			return m.layout(), nil
		case "esc":
			m.detail, m.panel = "", false
			return m.layout(), nil
		}
		if m.panel && len(m.asks) == 0 {
			switch msg.String() {
			case "up":
				m.selected = max(m.selected-1, 0)
			case "down":
				m.selected = min(m.selected+1, len(m.state.Agents)-1)
			case "enter":
				if m.selected < len(m.state.Agents) {
					m.detail, m.panel = m.state.Agents[m.selected].ID, false
				}
			}
			return m.layout(), nil
		}
		switch msg.String() {
		case "shift+enter", "alt+enter", "ctrl+j": // shift+enter needs the kitty keyboard protocol; the others work anywhere
			m.input.InsertString("\n")
			return m.layout(), nil
		case "enter":
			if value := m.input.Value(); strings.HasSuffix(value, "\\") && m.input.Line() == m.input.LineCount()-1 {
				// \ then Enter breaks the line in any terminal; Shift-Enter needs the kitty keyboard protocol
				m.input.SetValue(strings.TrimSuffix(value, "\\") + "\n")
				return m.layout(), nil
			}
			text := strings.TrimSpace(m.input.Value())
			m.input.Reset()
			if len(m.asks) > 0 {
				m.asks[0].reply <- text // buffered; while a question is open nothing goes to the conversation
				m.asks = m.asks[1:]
				return m.layout(), nil
			}
			if text != "" {
				m.send(text)
			}
			return m.layout(), nil
		case "pgup":
			m.conversation.PageUp()
			return m, nil
		case "pgdown":
			m.conversation.PageDown()
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m.layout(), cmd
	}
	return m.layout(), nil
}

// layout sizes the parts and refreshes the conversation, keeping the reader's place unless they were at the end.
func (m model) layout() model {
	m.answered(m.state.LastAnswer())
	m.input.MaxHeight = max(m.height/3, 3) // a third of the window; longer text scrolls inside the input
	m.input.SetWidth(max(m.width, 10))
	follow := m.conversation.AtBottom()
	width := m.mainWidth()
	m.conversation.SetWidth(width)
	m.conversation.SetHeight(max(m.height-m.input.Height()-m.boxHeight()-2, 1)) // status and activity lines
	if m.panel && len(m.asks) == 0 {
		m.input.Blur() // one place has the focus: the panel
	} else {
		m.input.Focus()
	}
	if agent := m.state.Agent(m.detail); agent != nil {
		m.conversation.SetContent(renderDetail(agent, width))
	} else {
		m.conversation.SetContent(renderConversation(m.state, width))
	}
	if follow {
		m.conversation.GotoBottom()
	}
	return m
}
