package main

import (
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
)

const ansiCyan = "\x1b[36m"

// heading opens the human output of a command: "◆ Title  context".
func heading(w io.Writer, title, context string) string {
	line := colorizeIcon(w, "◆", ansiCyan) + " " + styledText(w, title, ansiBold)
	if context != "" {
		line += "  " + styledText(w, context, ansiDim)
	}
	return line
}

// mark colors a state symbol. The symbol alone already carries the meaning.
func mark(w io.Writer, icon string) string {
	switch icon {
	case "✓":
		return colorizeIcon(w, icon, ansiGreen)
	case "!":
		return colorizeIcon(w, icon, ansiYellow)
	case "✗":
		return colorizeIcon(w, icon, ansiRed)
	case "–":
		return styledText(w, icon, ansiDim)
	}
	return colorizeIcon(w, icon, ansiCyan)
}

// nextStep renders the single suggested action: "› command  explanation".
func nextStep(w io.Writer, command, explanation string) string {
	line := mark(w, "›") + " " + styledText(w, command, ansiBold)
	if explanation != "" {
		line += "  " + styledText(w, explanation, ansiDim)
	}
	return line
}

// messagePrefixes maps how each catalog starts a line to its symbol in a terminal.
var messagePrefixes = []struct{ prefix, icon string }{
	{"error: ", "✗"}, {"erro: ", "✗"},
	{"warning: ", "!"}, {"aviso: ", "!"}, {"Warning: ", "!"}, {"Notice: ", "!"}, {"Aviso: ", "!"},
	{"correction: ", "›"}, {"correção: ", "›"},
}

// presentLine replaces the prefix of a diagnostic line by its symbol.
func presentLine(w io.Writer, line string) string {
	for _, item := range messagePrefixes {
		if rest, ok := strings.CutPrefix(line, item.prefix); ok {
			return mark(w, item.icon) + " " + rest
		}
	}
	return line
}

// terminalDiagnostics is the only place where diagnostics gain symbols. Redirected output keeps
// the catalog text, because it never goes through this writer.
type terminalDiagnostics struct {
	file   *os.File
	inLine bool
}

func presentDiagnostics(stderr io.Writer) io.Writer {
	if file, ok := stderr.(*os.File); ok && isTerminal(file) {
		return &terminalDiagnostics{file: file}
	}
	return stderr
}

func (d *terminalDiagnostics) Write(data []byte) (int, error) {
	var text strings.Builder
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if line == "" {
			continue
		}
		if !d.inLine {
			line = presentLine(d.file, line)
		}
		d.inLine = !strings.HasSuffix(line, "\n")
		text.WriteString(line)
	}
	if _, err := d.file.WriteString(text.String()); err != nil {
		return 0, err
	}
	return len(data), nil
}

// shellArgument quotes a value so that a shown command can be pasted.
func shellArgument(value string) string {
	if runtime.GOOS != "windows" {
		return shellKnowledgePath(value)
	}
	if value == "" || strings.ContainsAny(value, " \t&()[]{}^=;!'+,`~$@#") {
		return `"` + value + `"`
	}
	return value
}

func shellCommand(args ...string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = shellArgument(arg)
	}
	return strings.Join(quoted, " ")
}

// sameDirectory compares directories that may be reached through symbolic links.
func sameDirectory(first, second string) bool {
	return first != "" && second != "" && delegation.CanonicalRoot(first) == delegation.CanonicalRoot(second)
}

// openChatCommand enters the workspace, unless current is already its root, and starts the chat.
func openChatCommand(root, current, chat string) string {
	if sameDirectory(root, current) {
		return chat
	}
	separator := " && "
	if runtime.GOOS == "windows" {
		separator = "; " // Windows PowerShell has no &&.
	}
	return "cd " + shellArgument(root) + separator + chat
}

var agentNames = map[string]string{"claude": "Claude Code", "codex": "Codex", "antigravity": "Antigravity"}

func agentName(id string) string {
	if name, ok := agentNames[id]; ok {
		return name
	}
	return id
}
