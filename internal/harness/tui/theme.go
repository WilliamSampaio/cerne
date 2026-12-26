package tui

import "charm.land/lipgloss/v2"

// The palette's semantic roles (spec 043, plan decision 12). No other file sets a color. The colors are the terminal's
// 16 ANSI colors, so they follow its light or dark theme; Lip Gloss drops them under NO_COLOR or without color
// support. Every role that carries meaning also has a symbol or text, so nothing is told by color alone.
var (
	styleUser   = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(12)).Bold(true) // the person's ">"
	styleAgent  = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(13)).Bold(true) // the main agent's mark
	styleTool   = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(14)).Bold(true) // a tool's name and "⏺"
	styleTeam   = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(5)).Bold(true)  // subagents and teams
	styleOK     = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(2))             // ✓
	styleFail   = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(1))             // ✗ and errors
	styleWarn   = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(3))             // questions, pauses, warnings
	styleAccent = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(11)).Bold(true) // the working spinner
	styleMuted  = lipgloss.NewStyle().Faint(true)                                   // results, footer, times
	styleBold   = lipgloss.NewStyle().Bold(true)
	// styleBar is the thick bar on the left of the person's messages and of the input.
	styleBar = lipgloss.NewStyle().Border(lipgloss.ThickBorder(), false, false, false, true).BorderForeground(lipgloss.ANSIColor(12)).PaddingLeft(1)
)
