package main

import (
	"strings"
	"testing"
)

func TestAgentOptionsExplainUsageErrors(t *testing.T) {
	for _, args := range [][]string{{"--model"}, {"--resume", ""}, {"--max-steps", "0"}, {"--allow", "net"}, {"--resume", "a/b"}, {"--resume", "x", "--repo", "y"}, {"--bogus"}} {
		var stderr strings.Builder
		if _, code := parseAgentOptions(args, &stderr); code != 2 || !strings.HasPrefix(stderr.String(), "error: ") {
			t.Errorf("%q: code=%d stderr=%q", args, code, stderr.String())
		}
	}
	options, code := parseAgentOptions([]string{"--prompt", "hi", "--allow", "edit,shell", "--max-steps", "7", "--json"}, &strings.Builder{})
	if code != 0 || options.prompt != "hi" || !options.allow["edit_file"] || !options.allow["shell"] || options.limits.MaxSteps != 7 || !options.json {
		t.Fatalf("%+v %d", options, code)
	}
}
