package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func TestOutputJSONChannelsAndQuiet(t *testing.T) {
	var out, errOut bytes.Buffer
	output := newCommandOutput(&out, &errOut, outputOptions{JSON: true, Quiet: true})
	output.Progress("working")
	output.Warning("warning")
	if err := output.Result(map[string]any{"status": "ok"}); err != nil {
		t.Fatal(err)
	}
	output.Error("conflict", "localized", "try again")
	if strings.TrimSpace(out.String()) != `{"status":"ok"}` {
		t.Fatalf("stdout: %q", out.String())
	}
	var got map[string]map[string]string
	if err := json.Unmarshal(errOut.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["error"]["code"] != "conflict" || got["error"]["message"] != "localized" || got["error"]["hint"] != "try again" {
		t.Fatalf("stderr: %#v", got)
	}
}

func TestOutputNoColorWhenDisabled(t *testing.T) {
	for _, env := range []string{"NO_COLOR", "TERM"} {
		t.Run(env, func(t *testing.T) {
			if env == "NO_COLOR" {
				t.Setenv(env, "1")
			} else {
				t.Setenv(env, "dumb")
			}
			var out bytes.Buffer
			output := newCommandOutput(&out, io.Discard, outputOptions{Color: true})
			if err := output.Result("ok"); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "\x1b[") {
				t.Fatalf("cor em pipe: %q", out.String())
			}
		})
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestOutputBrokenPipeHasNoDiagnostic(t *testing.T) {
	var stderr bytes.Buffer
	output := newCommandOutput(brokenWriter{}, &stderr, outputOptions{})
	if err := output.Result("ok"); err != nil && !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected diagnostic: %s", stderr.String())
	}
}
