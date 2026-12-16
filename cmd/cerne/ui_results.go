package main

import (
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// doneMessages are the results that confirm a completed command; nextMessages tell what to do next.
var (
	doneMessages = []messageID{
		"skill.installed", "skill.already", "skill.available", "skill.machine", "skill.upgraded",
		"init.result", "init.result.workflow", "restore.result", "migrate.converted",
		"origin.set", "origin.unset", "unlink.removed", "link.unchanged", "link.updated",
		"workflow.unchanged", "workflow.completed",
		"triage.install.done", "triage.install.unchanged", "triage.uninstall.done", "triage.uninstall.absent",
		"triage.on", "triage.off", "triage.accept.none", "pipeline.validate.valid", "pipeline.validate.none",
		"runtime.set", "runtime.unset", "runtime.add", "runtime.remove", "runtime.block", "runtime.unblock",
		messageConfigSet, messageConfigUnset,
	}
	nextMessages = []messageID{"triage.install.next", "triage.install.codex-approval"}
)

// fieldWidth keeps fields printed one at a time in the same column: it fits the longest label.
const fieldWidth = 24

// terminalResults gives the short text results of a command the shared look. Commands that already
// draw their own layout receive the terminal itself.
type terminalResults struct {
	file       *os.File
	done, next []string
	started    bool
}

func presentResults(stdout io.Writer, args []string, messages localizer) io.Writer {
	file, ok := stdout.(*os.File)
	if !ok || !isTerminal(file) || len(args) == 0 {
		return stdout
	}
	for _, arg := range args {
		if arg == "--help" || arg == "--json" {
			return stdout
		}
	}
	switch args[0] {
	case "init", "restore", "link", "unlink", "origin", "migrate", "workflow", "skill", "triage", "runtime", "config":
	case "pipeline":
		if len(args) < 2 || args[1] == "show" || args[1] == "role" {
			return stdout
		}
	default:
		return stdout
	}
	starts := func(ids []messageID) []string {
		var found []string
		for _, id := range ids {
			template, _, _ := strings.Cut(messages.text(id), "%")
			template, _, _ = strings.Cut(template, "\n")
			if strings.TrimSpace(template) != "" {
				found = append(found, template)
			}
		}
		return found
	}
	return &terminalResults{file: file, done: starts(doneMessages), next: starts(nextMessages)}
}

func (r *terminalResults) Write(data []byte) (int, error) {
	lines := strings.SplitAfter(string(data), "\n")
	width := fieldWidth
	for _, line := range lines {
		if label, _, ok := resultField(line); ok && !r.special(line) {
			width = max(width, utf8.RuneCountInString(label))
		}
	}
	var text strings.Builder
	for _, line := range lines {
		if line != "" {
			text.WriteString(r.present(line, width))
			r.started = true
		}
	}
	if _, err := r.file.WriteString(text.String()); err != nil {
		return 0, err
	}
	return len(data), nil
}

func (r *terminalResults) special(line string) bool {
	return hasAnyPrefix(line, r.done) || hasAnyPrefix(line, r.next) || presentLine(r.file, line) != line
}

func (r *terminalResults) present(line string, width int) string {
	switch {
	case hasAnyPrefix(line, r.done):
		return mark(r.file, "✓") + " " + line
	case hasAnyPrefix(line, r.next):
		return mark(r.file, "›") + " " + line
	}
	if presented := presentLine(r.file, line); presented != line {
		return presented
	}
	if title, ok := strings.CutSuffix(line, ":\n"); ok && title != "" && title[0] != ' ' {
		separator := ""
		if r.started {
			separator = "\n"
		}
		return separator + styledText(r.file, title, ansiBold) + "\n"
	}
	if label, value, ok := resultField(line); ok {
		return "  " + alignedField(r.file, label, width, value)
	}
	return line
}

// resultField recognizes "Label: value" lines. Sentences and indented rows are left as they are.
func resultField(line string) (string, string, bool) {
	label, value, ok := strings.Cut(line, ": ")
	if !ok || label == "" || label[0] == ' ' || utf8.RuneCountInString(label) > 32 || strings.ContainsAny(label, ".,;/\\'\"") {
		return "", "", false
	}
	return label, value, true
}

func hasAnyPrefix(line string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}
