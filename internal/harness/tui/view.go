package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	labelWidth = 10
	panelWidth = 34 // agents and board, beside the conversation from 80 columns on
)

var (
	dim      = lipgloss.NewStyle().Faint(true)
	bold     = lipgloss.NewStyle().Bold(true)
	question = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
)

func (m model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	return view
}

func (m model) render() string {
	if m.width < 40 || m.height < 10 {
		return "Make the window larger to see the session."
	}
	main := m.conversation.View()
	switch {
	case m.width >= 80:
		main = lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(m.mainWidth()).Render(main), m.side())
	case m.panel:
		main = m.side() // narrow: Tab shows the panel instead of the conversation
	}
	parts := []string{main}
	if box := m.box(); box != "" {
		parts = append(parts, box)
	}
	return strings.Join(append(parts, m.activity(), m.input.View(), m.status()), "\n")
}

// activity is the line above the input that says whether the person waits, answers or types (tui-design: operation
// state stays visible while work runs).
func (m model) activity() string {
	switch {
	case len(m.asks) > 0:
		return bold.Render(clip("? waiting for your answer", m.width))
	case m.state.Activity() != "":
		return bold.Render(clip("● "+m.state.Activity()+"…", m.width))
	}
	return dim.Render("○ your turn")
}

// box is the open question, if any: while it shows, Enter answers it and nothing reaches the conversation.
func (m model) box() string {
	if len(m.asks) == 0 {
		return ""
	}
	text := strings.TrimRight(m.asks[0].text, " \n")
	footer := "Type the answer and press Enter."
	if waiting := len(m.asks) - 1; waiting > 0 {
		footer += fmt.Sprintf(" (+%d waiting)", waiting)
	}
	return question.Width(m.width).Render(text + "\n" + dim.Render(footer))
}

func (m model) boxHeight() int {
	if box := m.box(); box != "" {
		return strings.Count(box, "\n") + 1
	}
	return 0
}

func (m model) status() string {
	keys := "Alt-Enter new line · Tab agents · PgUp/PgDn scroll · Ctrl-C interrupt · /exit"
	switch {
	case m.detail != "":
		keys = "Esc conversation · PgUp/PgDn scroll"
	case m.panel:
		keys = "↑/↓ choose · Enter open · Tab back"
	}
	return dim.Render(clip("tokens "+shortTokens(m.state.Tokens)+" · "+keys, m.width)) // a wrapped status would push the screen up
}

func (m model) mainWidth() int {
	if m.width >= 80 {
		return m.width - panelWidth
	}
	return m.width
}

// side is the agents panel and, in a flow, the board (contracts/screen.md).
func (m model) side() string {
	width := panelWidth - 2
	if m.width < 80 {
		width = m.width - 2
	}
	inner := width - 2 // the left border and padding take two columns
	var rows []string
	for i, a := range m.state.Agents {
		tokens := ""
		if a.Tokens > 0 {
			tokens = " " + shortTokens(a.Tokens)
		}
		name := clip(strings.Repeat(" ", a.Depth)+a.Label(), max(inner-2-len(tokens), 4))
		row := symbol(a.State) + " " + name + strings.Repeat(" ", max(inner-2-lipgloss.Width(name)-len(tokens), 0)) + tokens
		if m.panel && i == m.selected {
			row = lipgloss.NewStyle().Reverse(true).Render(row)
		}
		rows = append(rows, row)
	}
	title := bold.Render("agents")
	if m.panel {
		title = lipgloss.NewStyle().Reverse(true).Render(" agents ") // the focus is here, not in the input
	}
	side := title + "\n" + strings.Join(rows, "\n")
	if len(m.board) > 0 {
		side += "\n\n" + bold.Render("board") + "\n" + lipgloss.NewStyle().Width(width).Render(strings.Join(m.board, "\n"))
	}
	return lipgloss.NewStyle().Width(width).PaddingLeft(1).BorderStyle(lipgloss.NormalBorder()).BorderLeft(true).Height(m.conversation.Height()).Render(side)
}

// symbol marks a state by shape, never by color alone (FR-013); the detail names it.
func symbol(state string) string {
	return map[string]string{"running": "●", "idle": "○", "done": "✓", "failed": "✗", "interrupted": "✗"}[state]
}

func clip(text string, width int) string {
	if runes := []rune(text); len(runes) > width {
		return string(runes[:width-1]) + "…"
	}
	return text
}

// renderDetail is one agent's text and tool calls, in log order.
func renderDetail(a *Agent, width int) string {
	head := bold.Render(fmt.Sprintf("%s · %s · %s tokens", a.Label(), a.State, shortTokens(a.Tokens)))
	return head + "\n\n" + lipgloss.NewStyle().Width(width).Render(strings.Join(a.Detail, "\n"))
}

// renderConversation lays the conversation out for width columns: a label column, then the wrapped text.
func renderConversation(s State, width int) string {
	entries := s.Conversation
	if s.Streaming != "" {
		entries = append(entries[:len(entries):len(entries)], Entry{Who: s.mainRole(), Text: s.Streaming})
	}
	var out []string
	for _, entry := range entries {
		if entry.Who == "" {
			entry.Who = "cerne" // reports and notices from the command, not from an agent
		}
		text := lipgloss.NewStyle().Width(max(width-labelWidth, 10)).Render(strings.TrimRight(entry.Text, "\n"))
		for i, line := range strings.Split(text, "\n") {
			label := strings.Repeat(" ", labelWidth)
			if i == 0 {
				label = bold.Render(fmt.Sprintf("%-*s", labelWidth, entry.Who))
			}
			out = append(out, label+line)
		}
		out = append(out, "")
	}
	return strings.Join(out, "\n")
}

func (s State) mainRole() string {
	if a := s.byID["main"]; a != nil && a.Role != "" {
		return a.Role
	}
	return "agent"
}

func shortTokens(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprint(n)
}
