package prompt

import (
	"fmt"
	"io"
	"strings"
)

func render(title string, options []Option, selected int, color bool) []string {
	lines := make([]string, 0, len(options)+1)
	lines = append(lines, question(title, color))
	for i, o := range options {
		icon := "○"
		if i == selected {
			icon = "●"
		}
		if o.Disabled {
			icon = "–"
		}
		line := "  " + icon + " " + o.Label
		if color && i == selected {
			line = "  \x1b[36m" + icon + "\x1b[0m \x1b[1m" + o.Label + "\x1b[0m"
		} else if color && o.Disabled {
			line = "  \x1b[2m" + icon + " " + o.Label + "\x1b[0m"
		}
		if o.Detail != "" {
			if color {
				line += " \x1b[2m" + o.Detail + "\x1b[0m"
			} else {
				line += " " + o.Detail
			}
		}
		lines = append(lines, line)
	}
	return lines
}

func visible(s string) string {
	var b strings.Builder
	escape := false
	for _, r := range s {
		if r == 27 {
			escape = true
			continue
		}
		if escape {
			if r == 'm' {
				escape = false
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
func lineRows(s string, width int) int {
	if width < 1 {
		width = 80
	}
	n := displayWidth(visible(s))
	if n == 0 {
		return 1
	}
	return (n-1)/width + 1
}
func clear(w io.Writer, rows int) {
	if rows == 0 {
		return
	}
	fmt.Fprintf(w, "\x1b[%dA", rows)
	for i := 0; i < rows; i++ {
		fmt.Fprint(w, "\r\x1b[2K\n")
	}
	fmt.Fprintf(w, "\x1b[%dA", rows)
}
func draw(w io.Writer, lines []string, width, previous int) int {
	clear(w, previous)
	rows := 0
	for _, line := range lines {
		fmt.Fprintln(w, line)
		rows += lineRows(line, width)
	}
	return rows
}

func question(title string, color bool) string {
	if color {
		return "\x1b[36m?\x1b[0m \x1b[1m" + title + "\x1b[0m"
	}
	return "? " + title
}

func answered(title, value string, color bool) string {
	if color {
		return "\x1b[32m✓\x1b[0m " + title + " \x1b[36m" + value + "\x1b[0m"
	}
	return "✓ " + title + " " + value
}
