package proctree

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestRunHonorsTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=TestRunChild")
	command.Env = append(os.Environ(), "CERNE_TREE_CHILD=1")
	start := time.Now()
	if err := Run(command); err == nil {
		t.Fatal("timed out process succeeded")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("process did not stop promptly")
	}
}

func TestRunChild(t *testing.T) {
	if os.Getenv("CERNE_TREE_CHILD") == "1" {
		time.Sleep(30 * time.Second)
	}
}
