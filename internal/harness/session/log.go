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
	"sync"
	"time"
)

type Event struct {
	V    int    `json:"v"`
	Seq  int    `json:"seq"`
	Time string `json:"time,omitempty"`
	Type string `json:"type"`
	// Agent is "main" or a subagent id; empty in spec 035 logs means "main".
	Agent string          `json:"agent,omitempty"`
	Turn  int             `json:"turn,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// Log is a session log seen by one agent. As gives the same log to another agent of the session.
type Log struct {
	ID, Path string
	agent    string
	w        *writer
}

// writer is shared by every agent of the session: one file, one lock, one sequence.
type writer struct {
	mu      sync.Mutex
	file    *os.File
	next    int
	unlock  func()
	observe func(Event) // spec 043: sees each written event, in file order; must not block
}

// As returns the log of another agent of the same session.
func (l *Log) As(agent string) *Log { return &Log{ID: l.ID, Path: l.Path, agent: agent, w: l.w} }

// Agent names the agent this log writes for.
func (l *Log) Agent() string { return l.agent }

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
	return &Log{ID: id, Path: path, agent: "main", w: &writer{file: file, next: 1, unlock: unlock}}, nil
}

func (l *Log) Append(kind string, turn int, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	w := l.w
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return errors.New("session log closed")
	}
	event := Event{V: 1, Seq: w.next, Time: time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), Type: kind, Agent: l.agent, Turn: turn, Data: raw}
	line, err := json.Marshal(event)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	if _, err = w.file.Write(line); err != nil {
		return err
	}
	if mustSync(kind) {
		if err = w.file.Sync(); err != nil {
			return err
		}
	}
	w.next++
	if w.observe != nil {
		w.observe(event)
	}
	return nil
}

// Observe hands every event written from now on, by any agent of the session, to fn. fn runs under the log's lock,
// so it keeps the file's order and must not block.
func (l *Log) Observe(fn func(Event)) {
	l.w.mu.Lock()
	defer l.w.mu.Unlock()
	l.w.observe = fn
}

func mustSync(kind string) bool {
	switch kind {
	case "session_started", "session_resumed", "subagent_started", "subagent_finished", "subagent_interrupted", "approval", "tool_call_started", "tool_call_interrupted", "compaction", "turn_finished", "error", "team_started", "team_delivered", "team_interrupted",
		"proposal", "proposal_decision", "research_started", "research_finished", "council_started", "council_finished", "decision_recorded", "flow_amended", "flow_saved", // spec 039
		"model_changed": // spec 043, /model
		return true
	}
	return false
}

// Close closes the session log for every agent.
// Closed tells whether Close ran, as when a flow took the session over.
func (l *Log) Closed() bool {
	l.w.mu.Lock()
	defer l.w.mu.Unlock()
	return l.w.file == nil
}

func (l *Log) Close() error {
	w := l.w
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	if w.unlock != nil {
		w.unlock()
		w.unlock = nil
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
