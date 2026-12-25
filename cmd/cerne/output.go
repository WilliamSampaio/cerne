package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

type outputOptions struct{ JSON, Quiet, Color bool }

type commandOutput struct {
	stdout, stderr io.Writer
	options        outputOptions
	emitted        bool
}

func newCommandOutput(stdout, stderr io.Writer, options outputOptions) *commandOutput {
	return &commandOutput{stdout: stdout, stderr: stderr, options: options}
}

func (o *commandOutput) Result(value any) error {
	if o.emitted {
		return fmt.Errorf("result already emitted")
	}
	o.emitted = true
	if o.options.JSON {
		return json.NewEncoder(o.stdout).Encode(value)
	}
	_, err := fmt.Fprintln(o.stdout, value)
	return err
}

func (o *commandOutput) Progress(message string) {
	if !o.options.Quiet {
		fmt.Fprintln(o.stderr, message)
	}
}

func (o *commandOutput) Warning(message string) {
	if !o.options.Quiet {
		fmt.Fprintln(o.stderr, message)
	}
}

func (o *commandOutput) Error(code, message, hint string) {
	if o.options.JSON {
		_ = json.NewEncoder(o.stderr).Encode(map[string]any{"error": map[string]string{"code": code, "message": message, "hint": hint}})
		return
	}
	if hint != "" {
		message += "\n" + hint
	}
	fmt.Fprintln(o.stderr, strings.TrimSpace(message))
}

func outputColorEnabled(options outputOptions, writer io.Writer) bool {
	if !options.Color || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	file, ok := writer.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
