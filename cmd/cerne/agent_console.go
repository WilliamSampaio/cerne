package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/tui"
	"github.com/WilliamSampaio/cerne-cli/internal/prompt"
)

// agentConsole is where the conversation reads what the person types and asks its questions (spec 043): the
// line-by-line text of specs 035–039, or the terminal view.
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

func (c *textConsole) Ask(ctx context.Context, question string, choice tui.Choice) (string, bool) {
	if choice.Secret {
		restore, err := hideTypedInput()
		if err != nil {
			fmt.Fprintln(c.out, "error: this terminal cannot hide what you type; use cerne agent connect")
			return "", false
		}
		defer func() { restore(); fmt.Fprintln(c.out) }() // the hidden Enter did not move the line
	}
	fmt.Fprint(c.out, question)
	select {
	case line, ok := <-c.lines:
		return line, ok
	case <-ctx.Done():
		fmt.Fprintln(c.out)
		return "", false
	}
}

// hideTypedInput turns the terminal's echo off until restore; an input that is not a terminal shows nothing anyway.
func hideTypedInput() (restore func(), err error) {
	if file, ok := setupInput().(*os.File); ok && terminalInput(file) {
		return prompt.HideInput(file)
	}
	return func() {}, nil
}

// useScreen tells whether cerne agent opens the terminal view (contracts/cli.md of spec 043).
func useScreen(options agentOptions, inputTerminal, outputTerminal bool, term string) bool {
	return inputTerminal && outputTerminal && term != "dumb" && !options.json && options.prompt == "" && !options.plain
}
