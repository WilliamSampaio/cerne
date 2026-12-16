package main

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	ansiBold = "\x1b[1m"
	ansiDim  = "\x1b[2m"

	columnGap = 2
)

// styledText wraps s with attr (ansiBold or ansiDim) when w is a colorable terminal; otherwise it
// returns s unchanged.
func styledText(w io.Writer, s, attr string) string {
	if !colorEnabled(w) {
		return s
	}
	return attr + s + ansiReset
}

// sectionTitle renders the name of a block. The caller leaves a blank line before it.
func sectionTitle(w io.Writer, title string) string {
	return styledText(w, title, ansiBold)
}

// columnWidth returns the display width (rune count) of the longest label, for aligning a single
// column across an entire command execution.
func columnWidth(labels []string) int {
	max := 0
	for _, label := range labels {
		if n := utf8.RuneCountInString(label); n > max {
			max = n
		}
	}
	return max
}

// alignedField renders "label" left-padded to width, columnGap spaces, then value. The label is
// dim when w is a colorable terminal.
func alignedField(w io.Writer, label string, width int, value string) string {
	pad := width - utf8.RuneCountInString(label)
	if pad < 0 {
		pad = 0
	}
	return styledText(w, label, ansiDim) + strings.Repeat(" ", pad+columnGap) + value
}

// renderVersion prints "cerne <version>". In a terminal, it uses the same heading as the commands.
func renderVersion(stdout io.Writer) {
	if layoutEnabled(stdout) {
		fmt.Fprintln(stdout, heading(stdout, "cerne "+version, ""))
		return
	}
	fmt.Fprintf(stdout, "cerne %s\n", version)
}
