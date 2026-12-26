package tools

import (
	"context"
	"runtime"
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

func TestRunShellReturnsWhenABackgroundChildKeepsOutputOpen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX background job")
	}
	start := time.Now()
	out, err := RunShell(t.Context(), t.TempDir(), "sleep 30 & echo started", 20*time.Second)
	if elapsed := time.Since(start); elapsed > 10*time.Second || err != nil || !strings.Contains(out, "started") {
		t.Fatalf("elapsed=%v out=%q err=%v", elapsed, out, err)
	}
}

func TestShellEnvironmentDropsProviderKeys(t *testing.T) {
	for _, name := range []string{"NVIDIA_API_KEY", "ANTHROPIC_API_KEY", "CERNE_X_API_KEY"} {
		t.Setenv(name, "secret-value")
	}
	for _, value := range safeEnvironment() {
		if strings.Contains(value, "secret-value") {
			t.Fatal(value)
		}
	}
}
