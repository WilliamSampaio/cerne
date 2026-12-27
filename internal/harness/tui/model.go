package tui

import (
	"context"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

// Options are what the command lends the view.
type Options struct {
	// Interrupt runs on Esc and Ctrl-C: in raw mode the keys never become a signal, so the command's own interrupt
	// handling (cancel the turn, refuse the open question, a second one exits) stays the single rule.
	Interrupt func(exit bool)
	// Commands are what the menu offers: slash commands as the person types "/", skills as they type "$".
	Commands []Command
}

// Command is a slash command or a skill: Name with its "/" or "$", Args when it takes some (the menu then completes it with a space).
type Command struct{ Name, Args, Description string }

// Option is one numbered answer to a question: Key is what the command receives, as if typed. A Header only names
// the options under it.
type Option struct {
	Key, Label string
	Header     bool
}

// Choice is a question with numbered answers (contracts/screen.md, Perguntas). Without options the question takes
// a typed line. With more than nine options the list scrolls and typing filters it.
type Choice struct {
	Title   string
	Options []Option
	Multi   bool // space marks options; the answer is the marked keys, joined by commas
	Secret  bool // the typed line shows as dots only
	Wait    bool // not a question: Title is the work going on, shown with the spinner until ctx ends or Esc
	Cancel  bool // Esc answers "" instead of interrupting the work
}

// maxNumbered is how many options have a number key.
const maxNumbered = 9

// filters tells whether typing filters the options, because they are too many for the number keys.
func (c Choice) filters() bool {
	count := 0
	for _, option := range c.Options {
		if !option.Header {
			count++
		}
	}
	return count > maxNumbered
}

// Screen runs the terminal view. Every method may be called from any goroutine.
type Screen struct {
	program   *tea.Program
	msgs      *queue[tea.Msg]
	lines     chan string
	done      chan struct{}
	err       error
	mu        sync.Mutex
	interrupt func(exit bool)
}

// New prepares the view on input and output (the terminal). Start runs it.
func New(options Options, input io.Reader, output io.Writer) *Screen {
	s := &Screen{msgs: newQueue[tea.Msg](), lines: make(chan string), done: make(chan struct{}), interrupt: options.Interrupt}
	typed := newQueue[string]() // typed lines wait in order while the command is busy with a turn
	options.Interrupt = func(exit bool) {
		s.mu.Lock()
		interrupt := s.interrupt
		s.mu.Unlock()
		if interrupt != nil {
			interrupt(exit)
		}
	}
	m := newModel(options, typed.push)
	m.profile = colorprofile.Detect(output, os.Environ()) // printed lines skip the program's own downsampling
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

// Start runs the view until Close or until the program ends; Lines closes then.
func (s *Screen) Start() {
	go func() {
		_, s.err = s.program.Run()
		close(s.done)
	}()
}

// Lines are the messages and commands the person sends; closed when the view ends.
func (s *Screen) Lines() <-chan string { return s.lines }

// Ask shows question in its own box and waits for the answer: the Key of the chosen option, or the typed line when
// choice has no options. False when ctx ends or the view closes.
func (s *Screen) Ask(ctx context.Context, question string, choice Choice) (string, bool) {
	reply := make(chan string, 1)
	if len(choice.Options) == 0 && !choice.Wait {
		choice.Title = strings.TrimRight(question, " \n")
	}
	s.msgs.push(askMsg{choice: choice, reply: reply})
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

// Replay prints the events already in the log, as on --resume.
func (s *Screen) Replay(events []session.Event) { s.msgs.push(replayMsg(events)) }

// Board shows the flow board's lines above the input while a flow runs; nil hides it.
func (s *Screen) Board(lines []string) { s.msgs.push(boardMsg(lines)) }

// Busy shows label with the spinner while a command works, and holds the input: what is typed then, such as a key,
// must not become a message. "" ends it.
func (s *Screen) Busy(label string) { s.msgs.push(busyMsg(label)) }

// Idle tells the view that the command waits for the person: nothing is working, whatever the log left open, as when
// a session was cut in the middle of a turn.
func (s *Screen) Idle() { s.msgs.push(idleMsg{}) }

// SetInterrupt points Esc and Ctrl-C at another interrupt, as when a flow runs with its own; it returns the
// previous one.
func (s *Screen) SetInterrupt(interrupt func(exit bool)) func(exit bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.interrupt
	s.interrupt = interrupt
	return previous
}

// Write prints what the command prints (reports, errors, notices) to the conversation, a whole line at a time.
func (s *Screen) Write(p []byte) (int, error) {
	s.msgs.push(outputMsg(string(p)))
	return len(p), nil
}

// Command shows a typed /command in the conversation, as the user's line, before its output.
func (s *Screen) Command(line string) { s.msgs.push(commandMsg(line)) }

// Copy puts text on the terminal's clipboard (OSC 52), for /copy.
func (s *Screen) Copy(text string) { s.msgs.push(copyMsg(text)) }

// Close ends the view: the bottom goes away, the conversation stays in the terminal.
func (s *Screen) Close() error {
	s.msgs.push(closeMsg{})
	<-s.done
	return s.err
}

type (
	askMsg struct {
		choice Choice
		reply  chan string
	}
	askDoneMsg struct{ reply chan string }
	eventMsg   session.Event
	replayMsg  []session.Event
	textMsg    string
	outputMsg  string
	commandMsg string
	boardMsg   []string
	busyMsg    string
	tickMsg    struct{}
	idleMsg    struct{}
	copyMsg    string
	closeMsg   struct{}
)

// model is the Bubble Tea model. It holds no harness rule: it shows state and hands typed lines on.
type model struct {
	options       Options
	send          func(string)
	state         State
	asks          []askMsg
	selected      int             // the highlighted option of the open question, among the visible ones
	filter        string          // what is typed to filter the open question's options
	secret        []rune          // what is typed in a secret question; it never goes to the input
	marked        map[string]bool // the keys marked in the open question, when it takes many
	history       []string        // the messages and commands sent, for up and down; answers and keys never enter it
	recall        int             // the one in the input; len(history) when none is
	draft         string          // what was typed before going up
	menu          int             // the highlighted command of the slash menu
	width, height int
	input         textarea.Model
	board         []string
	busy          string    // what a command is doing; the input is held meanwhile
	partial       string    // command output waiting for the end of its line
	since         time.Time // when the current work started
	sinceTokens   int       // the session's tokens then
	frame         int       // the spinner's frame
	ticking       bool
	help          bool // the shortcuts show under the input
	closing       bool
	now           func() time.Time
	profile       colorprofile.Profile // the terminal's colors; NO_COLOR or no color support drop them
}

func newModel(options Options, send func(string)) model {
	input := textarea.New()
	input.ShowLineNumbers = false
	input.SetPromptFunc(2, func(info textarea.PromptInfo) string { // "> " only on the first line, so a message reads as one
		if info.LineNumber == 0 {
			return styleUser.Render(">") + " "
		}
		return "  "
	})
	input.DynamicHeight = true      // grows with the wrapped text up to MaxHeight, set by the window in layout
	input.MaxContentHeight = 10_000 // without it the textarea refuses text past MaxHeight lines, cutting a long paste
	input.Placeholder = "Type a message · \\ then Enter for a new line"
	input.Focus()
	return model{options: options, send: send, input: input, width: 80, height: 24, now: time.Now, profile: colorprofile.TrueColor}
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var printed []Line
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.ColorProfileMsg:
		m.profile = msg.Profile
	case eventMsg:
		printed = m.state.Apply(session.Event(msg))
	case replayMsg:
		for _, event := range msg {
			printed = append(printed, m.state.Apply(event)...)
		}
		m.state.Settle() // what the log tells is past
	case idleMsg:
		m.state.Settle()
	case textMsg:
		m.state.Text(string(msg))
	case outputMsg:
		m.partial += string(msg)
		if i := strings.LastIndex(m.partial, "\n"); i >= 0 {
			for _, text := range strings.Split(m.partial[:i], "\n") {
				printed = append(printed, Line{Kind: "note", Text: text})
			}
			m.partial = m.partial[i+1:]
		}
	case commandMsg:
		printed = append(printed, Line{Kind: "you", Text: string(msg)})
	case boardMsg:
		m.board = msg
	case busyMsg:
		m.busy, m.since = string(msg), time.Time{}
	case askMsg:
		m.asks = append(m.asks, msg)
		if len(m.asks) == 1 {
			m.openQuestion()
			m.input.Reset()
		}
	case askDoneMsg:
		for i, ask := range m.asks {
			if ask.reply == msg.reply {
				m.asks = append(m.asks[:i:i], m.asks[i+1:]...)
				if i == 0 {
					m.openQuestion()
				}
				break
			}
		}
	case copyMsg:
		return m.layout(), tea.SetClipboard(string(msg))
	case tickMsg:
		m.ticking = false
		m.frame++
	case closeMsg:
		m.closing = true
		if m.partial != "" {
			printed = append(printed, Line{Kind: "note", Text: m.partial})
		}
		return m, tea.Sequence(m.print(printed), tea.Quit)
	case tea.PasteMsg:
		if len(m.asks) > 0 && m.asks[0].choice.Secret {
			m.secret = append(m.secret, []rune(strings.TrimSpace(msg.Content))...)
			return m.layout(), nil
		}
		if len(m.asks) > 0 && len(m.asks[0].choice.Options) > 0 {
			return m, nil // like typing: it could be a key pasted one question too early
		}
		if m.held() {
			return m, nil
		}
		m.input.InsertString(msg.Content) // a paste of many lines stays one message
	case tea.KeyPressMsg:
		if cmd, handled := m.key(msg); handled {
			m = m.layout()
			return m, tea.Batch(cmd, m.tick())
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m.layout(), cmd
	}
	m = m.layout()
	return m, tea.Batch(m.print(printed), m.tick())
}

// key handles the keys of the view; false leaves the key to the input.
func (m *model) key(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	key := msg.String()
	if key == "esc" && len(m.asks) > 0 && m.asks[0].choice.Cancel {
		m.answer("")
		return nil, true
	}
	if key == "ctrl+c" || key == "esc" && (len(m.asks) > 0 || m.working()) {
		if m.options.Interrupt != nil {
			m.options.Interrupt(key == "ctrl+c") // the command cancels the turn and refuses the open question
		}
		return nil, true
	}
	if len(m.asks) > 0 && len(m.asks[0].choice.Options) > 0 {
		m.optionKey(key, msg.Text)
		return nil, true // a question with options takes no typing
	}
	if len(m.asks) > 0 && m.asks[0].choice.Secret {
		switch {
		case key == "enter":
			m.answer(string(m.secret))
		case key == "backspace":
			m.secret = m.secret[:max(len(m.secret)-1, 0)]
		case key == "ctrl+u":
			m.secret = nil
		default:
			m.secret = append(m.secret, []rune(msg.Text)...)
		}
		return nil, true
	}
	if m.held() {
		return nil, true
	}
	if items := m.menuItems(); len(items) > 0 {
		switch key {
		case "up":
			m.menu = (m.menu + len(items) - 1) % len(items)
			return nil, true
		case "down":
			m.menu = (m.menu + 1) % len(items)
			return nil, true
		case "tab", "enter":
			c := items[min(m.menu, len(items)-1)]
			m.menu = 0
			if c.Args != "" || key == "tab" {
				m.input.SetValue(c.Name + " ")
				return nil, true
			}
			m.input.Reset()
			m.submit(c.Name)
			return nil, true
		}
	}
	if len(m.asks) == 0 && (key == "up" && m.browse(-1) || key == "down" && m.browse(1)) {
		return nil, true
	}
	switch key {
	case "shift+enter", "alt+enter", "ctrl+j": // shift+enter needs the kitty keyboard protocol; the others work anywhere
		m.input.InsertString("\n")
		return nil, true
	case "?":
		if m.input.Value() == "" && len(m.asks) == 0 {
			m.help = !m.help
			return nil, true
		}
	case "enter":
		if value := m.input.Value(); strings.HasSuffix(value, "\\") && m.input.Line() == m.input.LineCount()-1 {
			// \ then Enter breaks the line in any terminal; Shift-Enter needs the kitty keyboard protocol
			m.input.SetValue(strings.TrimSuffix(value, "\\") + "\n")
			return nil, true
		}
		text := strings.TrimSpace(m.input.Value())
		m.input.Reset()
		m.help = false
		if len(m.asks) > 0 {
			m.answer(text)
			return nil, true
		}
		if text != "" {
			m.submit(text)
		}
		return nil, true
	}
	m.help = false
	return nil, false
}

func (m *model) submit(text string) {
	if n := len(m.history); n == 0 || m.history[n-1] != text {
		m.history = append(m.history, text)
	}
	m.recall = len(m.history)
	m.send(text)
}

// browse puts the previous or next sent line in the input; false when the cursor still has lines to move through.
func (m *model) browse(step int) bool {
	info := m.input.LineInfo()
	if step < 0 && (m.input.Line() > 0 || info.RowOffset > 0) ||
		step > 0 && (m.input.Line() < m.input.LineCount()-1 || info.RowOffset < info.Height-1) {
		return false
	}
	next := m.recall + step
	if next < 0 || next > len(m.history) {
		return false
	}
	if m.recall == len(m.history) {
		m.draft = m.input.Value()
	}
	m.recall = next
	if next == len(m.history) {
		m.input.SetValue(m.draft)
	} else {
		m.input.SetValue(m.history[next])
	}
	return true
}

// menuItems are the commands whose name starts with what is typed, while it is one word after "/" or "$".
func (m model) menuItems() []Command {
	value := m.input.Value()
	if !strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "$") || strings.ContainsAny(value, " \n") || len(m.asks) > 0 {
		return nil
	}
	if m.recall < len(m.history) && value == m.history[m.recall] {
		return nil // a recalled command: up and down keep going through the history
	}
	var items []Command
	for _, c := range m.options.Commands {
		if strings.HasPrefix(c.Name, value) {
			items = append(items, c)
		}
	}
	return items
}

func (m *model) answer(text string) {
	m.asks[0].reply <- text // buffered; while a question is open nothing goes to the conversation
	m.asks = m.asks[1:]
	if m.busy != "" {
		m.since = time.Time{} // the time the person took to answer is not the command's
	}
	m.openQuestion()
}

// openQuestion starts the first waiting question with nothing typed or marked.
func (m *model) openQuestion() {
	m.selected, m.filter, m.secret, m.marked = -1, "", nil, map[string]bool{}
	m.move(1)
}

// visible are the open question's options that match the filter, with the headers that still have some.
func (m model) visible() []Option {
	if len(m.asks) == 0 {
		return nil
	}
	options, filter := m.asks[0].choice.Options, strings.ToLower(m.filter)
	if filter == "" {
		return options
	}
	var out []Option
	var header *Option
	for _, option := range options {
		if option.Header {
			header = &option
			continue
		}
		if !strings.Contains(strings.ToLower(option.Label), filter) {
			continue
		}
		if header != nil {
			out, header = append(out, *header), nil
		}
		out = append(out, option)
	}
	return out
}

// move highlights the next option up or down, past the headers.
func (m *model) move(step int) {
	options := m.visible()
	for range options {
		m.selected = (m.selected + step + len(options)) % len(options)
		if !options[m.selected].Header {
			return
		}
	}
}

// optionKey handles a key while a question with options is open.
func (m *model) optionKey(key, text string) {
	choice, options := m.asks[0].choice, m.visible()
	switch {
	case key == "up" || key == "k" && !choice.filters():
		m.move(-1)
	case key == "down" || key == "tab" || key == "j" && !choice.filters():
		m.move(1)
	case key == "enter" && len(options) > 0:
		var keys []string
		for _, option := range choice.Options {
			if m.marked[option.Key] {
				keys = append(keys, option.Key)
			}
		}
		if len(keys) == 0 {
			keys = []string{options[m.selected].Key}
		}
		m.answer(strings.Join(keys, ","))
	case key == "space" && choice.Multi && len(options) > 0:
		m.marked[options[m.selected].Key] = !m.marked[options[m.selected].Key]
	case choice.filters():
		if key == "backspace" && m.filter != "" {
			runes := []rune(m.filter)
			text = string(runes[:len(runes)-1])
		} else if text != "" {
			text = m.filter + text
		} else {
			return
		}
		m.filter, m.selected = text, -1
		m.move(1)
	default:
		n, err := strconv.Atoi(key)
		for i, option := range options {
			if option.Header {
				continue
			}
			if n--; err == nil && n == 0 {
				if choice.Multi {
					m.marked[option.Key] = !m.marked[option.Key]
				} else {
					m.selected = i // Enter answers: a number that did would leave the Enter to the next question
				}
				return
			}
		}
	}
}

func (m model) working() bool { return m.busy != "" || m.held() || m.state.Activity() != "" }

// held tells whether the input takes nothing because a command waits, with no question to answer.
func (m model) held() bool {
	if len(m.asks) > 0 {
		return m.asks[0].choice.Wait
	}
	return m.busy != ""
}

// tick keeps the spinner turning while there is work, and stops asking for frames when there is none.
func (m *model) tick() tea.Cmd {
	if !m.working() || m.ticking || m.closing {
		return nil
	}
	m.ticking = true
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

// print sends finished lines to the scrollback, above the bottom.
func (m model) print(lines []Line) tea.Cmd {
	if len(lines) == 0 {
		return nil
	}
	var text strings.Builder
	w := colorprofile.Writer{Forward: &text, Profile: m.profile}
	_, _ = w.WriteString(renderLines(lines, m.width))
	return tea.Println(text.String())
}

// layout sizes the input and tracks when work starts, for the working line.
func (m model) layout() model {
	m.input.MaxHeight = max(m.height/3, 3) // a third of the window; longer text scrolls inside the input
	m.input.SetWidth(max(m.width-4, 10))   // the border and its padding
	if m.working() && m.since.IsZero() {
		m.since, m.sinceTokens = m.now(), m.state.Tokens
	} else if !m.working() {
		m.since = time.Time{}
	}
	return m
}
