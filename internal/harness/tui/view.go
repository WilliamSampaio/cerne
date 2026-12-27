package tui

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// spinner turns while there is work (plan decision 9).
var spinner = []string{"·", "✢", "✳", "✶", "✻", "✽", "✻", "✶", "✳", "✢"}

const maxRunning = 4 // subagents the bottom lists; the rest are counted

func (m model) View() tea.View { return tea.NewView(m.render()) }

// render is the bottom of the view: everything above it is already in the terminal's scrollback.
func (m model) render() string {
	if m.closing {
		return ""
	}
	if m.width < 40 {
		return "Make the window wider to see the session."
	}
	parts := []string{""} // a blank line keeps the bottom off the last printed line
	if m.working() && (m.busy == "" || m.held()) {
		parts = append(parts, m.workLine())
		parts = append(parts, m.runningLines()...)
	}
	if len(m.board) > 0 {
		parts = append(parts, strings.Join(m.board, "\n"))
	}
	if len(m.asks) > 0 && !m.held() {
		parts = append(parts, m.questionBox())
	}
	if menu := m.menuLines(); menu != "" {
		parts = append(parts, menu)
	}
	parts = append(parts, m.inputBox())
	if m.help {
		parts = append(parts, styleMuted.Render(shortcuts))
	}
	parts = append(parts, m.footer())
	bottom := strings.Join(parts, "\n")
	if m.state.Streaming != "" { // the answer as it arrives, cut to the lines that fit above the rest
		room := max(m.height-lipgloss.Height(bottom)-1, 1)
		lines := strings.Split(renderLines([]Line{{Kind: "agent", Text: m.state.Streaming}}, m.width), "\n")
		bottom = strings.Join(lines[max(len(lines)-room, 0):], "\n") + "\n" + bottom
	}
	return bottom
}

const shortcuts = `  Enter send · \ then Enter, Alt-Enter or Ctrl-J new line · Esc interrupt · Ctrl-C interrupt, twice to exit
  ↑/↓ what you sent before · / commands · $ skills · ? close this help · the mouse wheel and selection are the terminal's`

func (m model) workLine() string {
	activity := m.state.Activity()
	if m.busy != "" {
		activity = m.busy
	}
	if len(m.asks) > 0 && m.held() {
		activity = m.asks[0].choice.Title
	}
	line := styleAccent.Render(spinner[m.frame%len(spinner)]) + " " + styleBold.Render(activity+"…")
	var facts []string
	if !m.since.IsZero() {
		facts = append(facts, elapsed(m.now().Sub(m.since)))
	}
	if spent := m.state.Tokens - m.sinceTokens; spent > 0 {
		facts = append(facts, shortTokens(spent)+" tokens")
	}
	facts = append(facts, "esc to interrupt")
	return clip(line+" "+styleMuted.Render("("+strings.Join(facts, " · ")+")"), m.width)
}

func (m model) runningLines() []string {
	running := m.state.Running()
	var lines []string
	for i, a := range running {
		if i == maxRunning {
			lines = append(lines, styleMuted.Render(fmt.Sprintf("  +%d more", len(running)-maxRunning)))
			break
		}
		indent := strings.Repeat("  ", a.Depth)
		lines = append(lines, clip(indent+styleTeam.Render("⏺ "+a.Label())+styleMuted.Render(fmt.Sprintf(" · %d calls · %s tokens", a.Calls, shortTokens(a.Tokens))), m.width))
		for _, recent := range a.Recent {
			lines = append(lines, clip(indent+styleMuted.Render("  ⎿ "+recent), m.width))
		}
	}
	return lines
}

// questionBox is the open question: while it shows, keys answer it and nothing reaches the conversation.
func (m model) questionBox() string {
	ask := m.asks[0]
	title := strings.TrimRight(ask.choice.Title, " \n")
	if lines := strings.Split(title, "\n"); len(lines) > max(m.height/2, 4) { // a long diff: its head, the rest is in the log
		keep := max(m.height/2, 4)
		title = strings.Join(lines[:keep], "\n") + styleMuted.Render(fmt.Sprintf("\n… %d more lines", len(lines)-keep))
	}
	body := []string{title, ""}
	footer := "Type the answer and press Enter"
	if len(ask.choice.Options) > 0 {
		body = append(body, m.optionLines()...)
		footer = "↑/↓ or a number, then Enter"
		if ask.choice.filters() {
			footer = "↑/↓, or type to filter, then Enter"
			body[1] = "Filter: " + m.filter
		}
		if ask.choice.Multi {
			marked := 0
			for _, on := range m.marked {
				if on {
					marked++
				}
			}
			takes := "Enter takes only the highlighted one"
			if marked > 0 {
				takes = fmt.Sprintf("Enter takes the %d marked", marked)
			}
			footer = "Space marks · " + strings.TrimSuffix(footer, ", then Enter") + " · " + takes
		}
	}
	if ask.choice.Secret {
		body = append(body, ansi.Truncate(strings.Repeat("•", len(m.secret)), max(m.width-6, 1), "…"))
	}
	if ask.choice.Cancel {
		footer += " · Esc cancels"
	} else {
		footer += " · Esc refuses"
	}
	if waiting := len(m.asks) - 1; waiting > 0 {
		footer += fmt.Sprintf(" · +%d waiting", waiting)
	}
	body = append(body, "", styleMuted.Render(footer))
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(styleWarn.GetForeground()).Padding(0, 1).Width(m.width)
	return box.Render(strings.Join(body, "\n"))
}

// optionLines are the open question's options, scrolled to keep the highlighted one in the window.
func (m model) optionLines() []string {
	choice, options := m.asks[0].choice, m.visible()
	if len(options) == 0 {
		return []string{styleMuted.Render("  nothing matches")}
	}
	var lines []string
	number := 0
	for i, option := range options {
		if option.Header {
			lines = append(lines, styleBold.Render(option.Label))
			continue
		}
		number++
		text := option.Label
		if !choice.filters() {
			text = fmt.Sprintf("%d. %s", number, text)
		}
		if choice.Multi && m.marked[option.Key] {
			text = "[x] " + text
		} else if choice.Multi {
			text = "[ ] " + text
		}
		text = ansi.Truncate(text, max(m.width-6, 1), "…") // the border, its padding and the mark
		if i == m.selected {
			text = styleWarn.Bold(true).Render("❯ " + text)
		} else {
			text = "  " + text
		}
		lines = append(lines, text)
	}
	if !choice.filters() {
		return lines
	}
	rows := max(m.height-14, 3)
	first := max(min(m.selected-rows/2, len(lines)-rows), 0)
	return lines[first:min(first+rows, len(lines))]
}

// menuLines lists the commands that match what is typed after "/" or "$" (contracts/screen.md, Teclas).
func (m model) menuLines() string {
	items := m.menuItems()
	if len(items) == 0 {
		return ""
	}
	width := 0
	for _, c := range items {
		width = max(width, len(c.Name))
	}
	var lines []string
	// The menu keeps to the window: with many skills it scrolls with the highlighted line.
	rows, selected := max(m.height-10, 3), min(m.menu, len(items)-1)
	first := max(selected-rows+1, 0)
	for i, c := range items[first:min(first+rows, len(items))] {
		line := fmt.Sprintf("  %-*s  %s", width, c.Name, styleMuted.Render(c.Description))
		if first+i == selected {
			line = styleUser.Render("▌") + lipgloss.NewStyle().Reverse(true).Render(fmt.Sprintf(" %-*s  %s", width, c.Name, c.Description))
		}
		lines = append(lines, clip(line, m.width))
	}
	return strings.Join(lines, "\n")
}

// inputBox is the input with the bar on its left and, under it, who answers.
func (m model) inputBox() string {
	who := styleAgent.Render(m.mainLabel())
	if m.state.Model != "" {
		who += styleMuted.Render(" · " + m.state.Model)
	}
	input := m.input.View()
	if m.held() {
		input = styleMuted.Render("Wait: nothing you type now is sent")
	}
	return styleBar.Render(lipgloss.JoinVertical(lipgloss.Left, input, clip(who, m.width-2)))
}

func (m model) mainLabel() string {
	if main := m.state.Agent("main"); main != nil {
		return main.Label()
	}
	return "agent"
}

// footer is the folder on the left and the session's numbers on the right.
func (m model) footer() string {
	right := shortTokens(m.state.Tokens) + " tokens"
	if m.state.Input > 0 && m.state.CacheRead > 0 {
		right += fmt.Sprintf(" · %d%% cache", m.state.CacheRead*100/m.state.Input)
	}
	right += " · / commands · $ skills · ? shortcuts"
	left := m.state.CWD
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(left, home) {
		left = "~" + strings.TrimPrefix(left, home)
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 2
	if gap < 2 {
		return styleMuted.Render(clip(" "+right, m.width))
	}
	return styleMuted.Render(" " + left + strings.Repeat(" ", gap) + right)
}

// renderLines lays finished lines out for width columns (contracts/screen.md, Linhas do histórico).
func renderLines(lines []Line, width int) string {
	var out []string
	for _, line := range lines {
		indent := strings.Repeat("  ", line.Depth)
		wrap := func(text string, used int) []string {
			lines := strings.Split(lipgloss.NewStyle().Width(max(width-used, 10)).Render(text), "\n")
			for i := range lines {
				lines[i] = strings.TrimRight(lines[i], " ") // the wrap pads to the width; the scrollback needs no padding
			}
			return lines
		}
		switch line.Kind {
		case "you":
			out = append(out, "")
			for _, text := range wrap(line.Text, 2) {
				out = append(out, styleBar.Render(text))
			}
		case "agent":
			out = append(out, "")
			for _, text := range wrap(strings.TrimRight(line.Text, "\n"), 2) {
				out = append(out, "  "+text)
			}
		case "meta":
			label, rest, _ := strings.Cut(line.Text, " · ")
			out = append(out, "  "+styleAgent.Render(label)+styleMuted.Render(" · "+rest))
		case "tool":
			name, argument, _ := strings.Cut(line.Text, "(")
			out = append(out, clip(indent+"  "+styleTool.Render("⏺ "+name)+styleMuted.Render("("+argument), width))
		case "result":
			out = append(out, clip(indent+styleMuted.Render("    ⎿ "+line.Text), width))
		case "team":
			out = append(out, clip(indent+"  "+styleTeam.Render("⏺ "+line.Text), width))
		case "ok":
			out = append(out, clip(indent+"  "+styleOK.Render("✓ ")+line.Text, width))
		case "fail":
			out = append(out, clip(indent+"  "+styleFail.Render("✗ ")+line.Text, width))
		default: // what the command printed
			if strings.Contains(line.Text, "\x1b[") { // the command colored it itself
				for _, text := range wrap(line.Text, 2) {
					out = append(out, "  "+text)
				}
				continue
			}
			style := styleMuted
			switch {
			case strings.HasPrefix(line.Text, "error"):
				style = styleFail
			case strings.HasPrefix(line.Text, "warning"), strings.HasPrefix(line.Text, "Unknown command"):
				style = styleWarn
			}
			for _, text := range wrap(line.Text, 2) {
				out = append(out, "  "+style.Render(text))
			}
		}
	}
	return strings.Join(out, "\n")
}

// clip cuts a line, styles included, to width columns.
func clip(text string, width int) string {
	if lipgloss.Width(text) <= width {
		return text
	}
	return lipgloss.NewStyle().MaxWidth(max(width-1, 1)).Render(text) + "…"
}
