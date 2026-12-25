package session

import (
	"errors"
	"testing"
)

func TestResumeRefusesASessionHeldByAnotherProcess(t *testing.T) {
	log, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append("session_started", 0, map[string]any{"cwd": t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Resume(log.Path); !errors.Is(err, ErrBusy) {
		t.Fatalf("resume while open: %v", err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	resumed, _, err := Resume(log.Path)
	if err != nil {
		t.Fatalf("resume after close: %v", err)
	}
	if _, _, err := Resume(log.Path); !errors.Is(err, ErrBusy) {
		t.Fatalf("second resume: %v", err)
	}
	resumed.Close()
}
