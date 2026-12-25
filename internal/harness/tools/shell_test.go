package tools

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestShellTimeoutAndOutput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	output, err := RunShell(ctx, t.TempDir(), "printf hello", time.Second)
	if err != nil || output != "hello" {
		t.Fatalf("%q %v", output, err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := RunShell(ctx, t.TempDir(), "sleep 2", time.Second); err == nil {
		t.Fatal("timeout ignored")
	}
}

func TestShellOutputLimitKeepsBeginningAndEnd(t *testing.T) {
	var output limitedOutput
	output.Write([]byte(strings.Repeat("A", 20000)))
	output.Write([]byte(strings.Repeat("B", 20000)))
	got := output.String()
	if len(got) > 32<<10 || !strings.HasPrefix(got, "AAAA") || !strings.HasSuffix(got, "BBBB") || !strings.Contains(got, "truncated") {
		t.Fatalf("length=%d prefix=%q suffix=%q", len(got), got[:min(4, len(got))], got[max(0, len(got)-4):])
	}
}
