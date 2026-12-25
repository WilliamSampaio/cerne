// Package session stores and projects the agent's append-only event log.
package session

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/filelock"
	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Event struct {
	V    int             `json:"v"`
	Seq  int             `json:"seq"`
	Time string          `json:"time,omitempty"`
	Type string          `json:"type"`
	Turn int             `json:"turn,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

type Log struct {
	ID, Path string
	file     *os.File
	next     int
	unlock   func()
}

// ErrBusy means another process holds the session: two writers would repeat sequence numbers.
var ErrBusy = errors.New("agent-session-busy")

func lockSession(path string) (func(), error) {
	unlock, err := filelock.Lock(strings.TrimSuffix(path, ".jsonl")+".lock", true, 0)
	if errors.Is(err, filelock.ErrLocked) {
		return nil, ErrBusy
	}
	return unlock, err
}

func Create(directory string) (*Log, error) {
	if err := privatefile.EnsureDir(directory); err != nil {
		return nil, err
	}
	random := make([]byte, 3)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	id := time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(random)
	path := filepath.Join(directory, id+".jsonl")
	unlock, err := lockSession(path)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		unlock()
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		file.Close()
		unlock()
		return nil, err
	}
	return &Log{ID: id, Path: path, file: file, next: 1, unlock: unlock}, nil
}

func (l *Log) Append(kind string, turn int, data any) error {
	if l.file == nil {
		return errors.New("session log closed")
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	event := Event{V: 1, Seq: l.next, Time: time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), Type: kind, Turn: turn, Data: raw}
	line, err := json.Marshal(event)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	if _, err = l.file.Write(line); err != nil {
		return err
	}
	if mustSync(kind) {
		if err = l.file.Sync(); err != nil {
			return err
		}
	}
	l.next++
	return nil
}

func mustSync(kind string) bool {
	switch kind {
	case "session_started", "session_resumed", "approval", "tool_call_started", "tool_call_interrupted", "compaction", "turn_finished", "error":
		return true
	}
	return false
}

func (l *Log) Close() error {
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	if l.unlock != nil {
		l.unlock()
		l.unlock = nil
	}
	return err
}

// Read tolerates only a damaged final line. It never modifies the log.
func Read(path string) ([]Event, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer file.Close()
	reader := bufio.NewReader(file)
	var events []Event
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) == 0 && errors.Is(readErr, io.EOF) {
			return events, "", nil
		}
		if readErr != nil {
			return events, "invalid final line", nil
		}
		var event Event
		if err := json.Unmarshal(line, &event); err != nil {
			return events, "", fmt.Errorf("invalid event after seq %d: %w", len(events), err)
		}
		if event.V > 1 {
			return events, "", fmt.Errorf("agent-session-version-unsupported")
		}
		if event.V != 1 || event.Seq != len(events)+1 {
			return events, "", fmt.Errorf("invalid event sequence after seq %d", len(events))
		}
		events = append(events, event)
	}
}
