package tools

import (
	"context"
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
