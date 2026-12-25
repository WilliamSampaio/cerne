package filelock

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestLockAcrossProcessesAndReleaseOnExit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	unlock, err := Lock(path, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path, true, 0); !errors.Is(err, ErrLocked) {
		t.Fatalf("second lock: %v", err)
	}
	runChild := func() error {
		child := exec.Command(os.Args[0], "-test.run=TestLockChild")
		child.Env = append(os.Environ(), "CERNE_LOCK_CHILD="+path)
		return child.Run()
	}
	if err := runChild(); err == nil {
		t.Fatal("child acquired busy lock")
	}
	unlock()
	if err := runChild(); err != nil {
		t.Fatalf("child after release: %v", err)
	}
}

func TestLockChild(t *testing.T) {
	path := os.Getenv("CERNE_LOCK_CHILD")
	if path == "" {
		return
	}
	unlock, err := Lock(path, true, 0)
	if err != nil {
		os.Exit(1)
	}
	unlock()
}

func TestLockWaitTimesOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	unlock, err := Lock(path, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	start := time.Now()
	if _, err := Lock(path, true, 50*time.Millisecond); !errors.Is(err, ErrLocked) {
		t.Fatalf("wait: %v", err)
	}
	if time.Since(start) < 40*time.Millisecond {
		t.Fatal("returned before wait elapsed")
	}
}
