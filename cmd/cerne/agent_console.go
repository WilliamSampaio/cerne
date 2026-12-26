package main

import (
	"bufio"
	"context"
	"fmt"
	"io"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/tui"
)

// agentConsole is where the conversation reads what the person types and asks its questions (spec 043): the
// line-by-line text of specs 035–039, or the full-screen view.
type agentConsole interface {
	Lines() <-chan string
	// Ask asks question and returns the answer; false: input ended or ctx was cancelled. The text console prints
	// question as it always did; the terminal view shows choice, with numbered options, when it has some.
	Ask(ctx context.Context, question string, choice tui.Choice) (string, bool)
}

// textConsole is the line-by-line console: one reader for the whole conversation, so a question can stop waiting
// when Ctrl-C cancels the turn.
type textConsole struct {
	lines chan string
	out   io.Writer
}

func newTextConsole(in io.Reader, out io.Writer) *textConsole {
	c := &textConsole{lines: make(chan string), out: out}
	go func() {
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			c.lines <- scanner.Text()
		}
		close(c.lines)
	}()
	return c
}

func (c *textConsole) Lines() <-chan string { return c.lines }

func (c *textConsole) Ask(ctx context.Context, question string, _ tui.Choice) (string, bool) {
	fmt.Fprint(c.out, question)
	select {
	case line, ok := <-c.lines:
		return line, ok
	case <-ctx.Done():
		fmt.Fprintln(c.out)
		return "", false
	}
}

// useScreen tells whether cerne agent opens the full-screen view (contracts/cli.md of spec 043).
func useScreen(options agentOptions, inputTerminal, outputTerminal bool, term string) bool {
	return inputTerminal && outputTerminal && term != "dumb" && !options.json && options.prompt == "" && !options.plain
}
