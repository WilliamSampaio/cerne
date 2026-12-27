package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type Summary struct {
	ID           string `json:"id"`
	CWD          string `json:"cwd"`
	Model        string `json:"model"`
	CreatedAt    string `json:"created_at"`
	LastEventAt  string `json:"last_event_at"`
	FirstMessage string `json:"first_message"`
}

func Resume(path string) (_ *Log, _ Projection, err error) {
	unlock, err := lockSession(path)
	if err != nil {
		return nil, Projection{}, err
	}
	defer func() {
		if err != nil {
			unlock()
		}
	}()
	events, warning, err := Read(path)
	if err != nil {
		return nil, Projection{}, err
	}
	if len(events) == 0 || events[0].Type != "session_started" {
		return nil, Projection{}, errors.New("agent-session-invalid")
	}
	var started struct {
		CWD string `json:"cwd"`
	}
	if err := json.Unmarshal(events[0].Data, &started); err != nil {
		return nil, Projection{}, err
	}
	if info, err := os.Stat(started.CWD); err != nil || !info.IsDir() {
		return nil, Projection{}, errors.New("agent-session-cwd-missing")
	}
	if warning != "" {
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, Projection{}, err
		}
		end := bytes.LastIndexByte(content, '\n') + 1
		if end == 0 {
			return nil, Projection{}, errors.New("agent-session-invalid")
		}
		if err := os.Truncate(path, int64(end)); err != nil {
			return nil, Projection{}, err
		}
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, Projection{}, err
	}
	log := &Log{ID: strings.TrimSuffix(filepath.Base(path), ".jsonl"), Path: path, agent: "main", w: &writer{file: file, next: len(events) + 1, unlock: unlock}}
	pending := map[string]string{} // call id -> agent
	running := map[string]bool{}   // subagents without subagent_finished
	teams := map[string]Event{}    // team runs without a delivery, by run id
	subagents := 0
	for _, event := range events {
		var data struct {
			CallID string `json:"call_id"`
			Run    string `json:"run"`
		}
		_ = json.Unmarshal(event.Data, &data)
		switch event.Type {
		case "tool_call_started":
			pending[data.CallID] = event.Agent
		case "tool_call_finished", "tool_call_interrupted":
			delete(pending, data.CallID)
		case "subagent_started":
			running[event.Agent] = true
			subagents++
		case "subagent_finished", "subagent_interrupted":
			delete(running, event.Agent)
		case "team_started":
			teams[data.Run] = event
		case "team_delivered", "team_interrupted":
			delete(teams, data.Run)
		}
	}
	// A subagent cut off by the crash is marked, never run again; its delegate call is interrupted below (FR-020).
	for _, agent := range slices.Sorted(maps.Keys(running)) {
		if err := log.As(agent).Append("subagent_interrupted", 0, map[string]any{}); err != nil {
			log.Close()
			return nil, Projection{}, err
		}
	}
	// A team cut off before its delivery is marked, never run again (spec 037, FR-019).
	for _, run := range slices.Sorted(maps.Keys(teams)) {
		var started struct {
			Team string `json:"team"`
		}
		_ = json.Unmarshal(teams[run].Data, &started)
		if err := log.As(teams[run].Agent).Append("team_interrupted", 0, map[string]string{"run": run, "team": started.Team}); err != nil {
			log.Close()
			return nil, Projection{}, err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(pending)) {
		agent := pending[id]
		if agent == "" {
			agent = "main"
		}
		if err := log.As(agent).Append("tool_call_interrupted", 0, map[string]string{"call_id": id}); err != nil {
			log.Close()
			return nil, Projection{}, err
		}
		events = append(events, Event{V: 1, Seq: log.w.next - 1, Type: "tool_call_interrupted", Agent: agent, Data: json.RawMessage(fmt.Sprintf(`{"call_id":%q}`, id))})
	}
	if err := log.Append("session_resumed", 0, map[string]any{"pid": os.Getpid()}); err != nil {
		log.Close()
		return nil, Projection{}, err
	}
	projection := Project(events)
	projection.Warning, projection.Subagents = warning, subagents
	return log, projection, nil
}

func List(directory string) ([]Summary, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return []Summary{}, nil
	}
	if err != nil {
		return nil, err
	}
	var sessions []Summary
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		events, _, err := Read(filepath.Join(directory, entry.Name()))
		if err != nil || len(events) == 0 {
			continue
		}
		item := Summary{ID: strings.TrimSuffix(entry.Name(), ".jsonl"), CreatedAt: events[0].Time, LastEventAt: events[len(events)-1].Time}
		var meta struct {
			CWD   string `json:"cwd"`
			Model string `json:"model"`
		}
		_ = json.Unmarshal(events[0].Data, &meta)
		item.CWD, item.Model = meta.CWD, meta.Model
		// A flow or team session is named by its goal; the first message there is the task block of a member.
		for _, event := range events {
			var data struct {
				Text, Goal, Run string
				Task            struct{ Goal string }
				Skill           *SkillUse
			}
			_ = json.Unmarshal(event.Data, &data)
			title := ""
			switch {
			case event.Type == "flow_started":
				title = data.Goal
			case event.Type == "team_started" && data.Run == "main":
				title = data.Task.Goal
			case event.Type == "user_message":
				title = TypedText(data.Skill, data.Text)
			default:
				continue
			}
			text := []rune(strings.Join(strings.Fields(title), " "))
			if len(text) > 80 {
				text = text[:80]
			}
			item.FirstMessage = string(text)
			break
		}
		sessions = append(sessions, item)
	}
	sort.Slice(sessions, func(i, j int) bool { return sessions[i].LastEventAt > sessions[j].LastEventAt })
	return sessions, nil
}
