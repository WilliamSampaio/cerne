// Package tui is the terminal view of cerne agent (spec 043). It shows what the harness already produces: the
// session's events, the flow board and the questions waiting for the person. It holds no harness rule.
//
// The view is inline (revision 2): what is finished goes to the terminal's own scrollback, and only the bottom (work
// in progress, the open question, the input and the footer) is redrawn.
package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

// recentCalls is how many of a running subagent's calls the bottom shows.
const recentCalls = 3

// Line is one finished line of the conversation, printed once to the scrollback.
type Line struct {
	Kind  string // you, agent, meta, tool, result, team, ok, fail, note
	Text  string
	Depth int // indentation: 0 for the main agent, 1 for its subagents and teams, more below
}

// Agent is a subagent or a team run while it works.
type Agent struct {
	ID, Role, Team string // Team: the team a member works in, or the team of a team run
	Depth          int
	State          string // running, idle (main between turns), done, failed, interrupted
	Tokens, Calls  int
	Recent         []string  // the last calls, as "tool(argument)"
	Started        time.Time // from the log; zero when the log has no time
	run            bool      // a team run, not an agent
}

// Label names the agent for the person: a role or a team, never a log ID.
func (a *Agent) Label() string {
	if a.run {
		return "team " + a.Team
	}
	if a.Role == "" {
		return "agent"
	}
	return a.Role
}

type call struct{ name, argument string }

// State is what the bottom shows, rebuilt from events alone (SC-005).
type State struct {
	Agents    []*Agent // every agent of the session, in order of arrival
	Tokens    int
	Input     int // input tokens, of which CacheRead came from the provider's cache
	CacheRead int
	Model     string // the main agent's model, with the effort when one was chosen
	CWD       string
	Streaming string // the main agent's answer while it streams; replaced by the logged text
	last      string // the main agent's last answer
	byID      map[string]*Agent
	calls     map[string]call
	mainAt    time.Time // the main agent's last event, to time its next answer
}

func (s *State) agent(id string) *Agent {
	if id == "" {
		id = "main" // spec 035 logs leave main's events without an agent
	}
	if s.byID == nil {
		s.byID, s.calls = map[string]*Agent{}, map[string]call{}
	}
	a, ok := s.byID[id]
	if !ok {
		a = &Agent{ID: id, State: "running"}
		if id == "main" {
			a.State = "idle"
		}
		s.byID[id] = a
		s.Agents = append(s.Agents, a)
	}
	return a
}

// withEffort is the model as the person sees it, with its effort when they chose one.
func withEffort(model, effort string) string {
	if effort == "" || effort == "default" {
		return model
	}
	return model + " · " + effort
}

// Agent returns the agent of id, or nil.
func (s *State) Agent(id string) *Agent { return s.byID[id] }

// Apply folds one event into the state and returns the lines it finished. Unknown events and malformed data are
// ignored: the log is the truth, the view only shows it.
func (s *State) Apply(event session.Event) []Line {
	var data struct {
		Role, Text, Status, Name, Output, Run, Team, Model, Effort, CWD string
		CallID                                                          string `json:"call_id"`
		Depth                                                           int
		Usage                                                           struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
			CacheRead    int `json:"cache_read_input_tokens"`
		}
		Delivery struct{ Status, Summary string }
		Skill    *session.SkillUse
		Items    []struct {
			Type, Text, Name string
			CallID           string `json:"call_id"`
			Arguments        json.RawMessage
		}
	}
	_ = json.Unmarshal(event.Data, &data)
	at, _ := time.Parse(time.RFC3339Nano, event.Time)
	a := s.agent(event.Agent)
	took := time.Duration(0)
	if a.ID == "main" && !at.IsZero() {
		if !s.mainAt.IsZero() {
			took = at.Sub(s.mainAt)
		}
		s.mainAt = at
	}
	switch event.Type {
	case "session_started", "session_resumed":
		if data.Role != "" {
			a.Role = data.Role
		}
		if a.ID == "main" && data.Model != "" {
			s.Model, s.CWD = withEffort(data.Model, data.Effort), data.CWD
		}
	case "model_changed":
		if a.ID == "main" && data.Model != "" {
			s.Model = withEffort(data.Model, data.Effort)
		}
	case "user_message":
		if a.ID == "main" {
			a.State = "running"
			return []Line{{Kind: "you", Text: session.TypedText(data.Skill, data.Text)}}
		}
	case "turn_finished":
		if a.ID == "main" {
			a.State = "idle"
		}
	case "model_response":
		tokens := data.Usage.InputTokens + data.Usage.OutputTokens
		a.Tokens += tokens
		s.Tokens += tokens
		s.Input += data.Usage.InputTokens
		s.CacheRead += data.Usage.CacheRead
		var lines []Line
		for _, item := range data.Items {
			switch item.Type {
			case "message":
				if a.ID == "main" {
					s.Streaming, s.last = "", item.Text
					meta := a.Label()
					if s.Model != "" {
						meta += " · " + s.Model
					}
					if took > 0 {
						meta += " · " + seconds(took)
					}
					meta += " · " + shortTokens(tokens) + " tokens"
					lines = append(lines, Line{Kind: "agent", Text: item.Text}, Line{Kind: "meta", Text: meta})
				}
			case "tool_call":
				var input map[string]any
				_ = json.Unmarshal(item.Arguments, &input)
				c := call{item.Name, MainArgument(item.Name, input)}
				s.calls[item.CallID] = c
				if a.ID != "main" {
					a.Calls++
					a.Recent = append(a.Recent, c.name+"("+c.argument+")")
					if len(a.Recent) > recentCalls {
						a.Recent = a.Recent[len(a.Recent)-recentCalls:]
					}
				}
			}
		}
		return lines
	case "tool_call_finished":
		c, ok := s.calls[data.CallID]
		delete(s.calls, data.CallID)
		if ok && a.ID == "main" {
			return []Line{{Kind: "tool", Text: c.name + "(" + c.argument + ")"}, {Kind: "result", Text: Summary(c.name, data.Status, data.Output)}}
		}
	case "subagent_started":
		a.Role, a.Depth, a.State, a.Started = data.Role, data.Depth, "running", at
		if t := s.byID[data.CallID]; t != nil && t.run { // a team member: its call is the team run
			a.Team, a.Depth = t.Team, t.Depth+1
		}
	case "subagent_finished", "subagent_interrupted":
		a.State = "interrupted"
		if event.Type == "subagent_finished" {
			a.State = finalState(data.Status)
		}
		kind, text := "ok", a.Label()
		if a.State != "done" {
			kind, text = "fail", text+" "+a.State
		}
		text += fmt.Sprintf(" · %d calls · %s tokens", a.Calls, shortTokens(a.Tokens))
		if !a.Started.IsZero() && !at.IsZero() {
			text += " · " + elapsed(at.Sub(a.Started))
		}
		return []Line{{Kind: kind, Text: text, Depth: a.Depth}}
	case "team_started":
		t := s.agent(data.Run)
		t.Team, t.Depth, t.State, t.run, t.Started = data.Team, a.Depth+1, "running", true, at
		return []Line{{Kind: "team", Text: "team " + data.Team + " started", Depth: t.Depth - 1}}
	case "team_delivered", "team_interrupted":
		t := s.agent(data.Run)
		t.State = "interrupted"
		if event.Type == "team_delivered" {
			t.State = finalState(data.Delivery.Status)
		}
		kind := "ok"
		if t.State != "done" {
			kind = "fail"
		}
		status := data.Delivery.Status
		if status == "" {
			status = "interrupted"
		}
		return []Line{{Kind: kind, Text: "team " + t.Team + ": " + status, Depth: t.Depth - 1}}
	}
	return nil
}

// Running are the subagents working now, in order of arrival; team runs are left out, their members show.
func (s *State) Running() []*Agent {
	var running []*Agent
	for _, a := range s.Agents {
		if a.State == "running" && a.ID != "main" && !a.run {
			running = append(running, a)
		}
	}
	return running
}

// Activity says what is working now, so the person knows whether to wait or to type; empty when nothing is.
func (s *State) Activity() string {
	running := s.Running()
	if n := len(running); n > 0 {
		a := running[n-1]
		if a.Team != "" {
			return "team " + a.Team + " working · " + a.Label()
		}
		return a.Label() + " working"
	}
	if main := s.byID["main"]; main != nil && main.State == "running" {
		return main.Label() + " working"
	}
	return ""
}

// Settle ends what still counts as working.
func (s *State) Settle() {
	for _, a := range s.Agents {
		if a.State != "running" {
			continue
		}
		if a.State = "interrupted"; a.ID == "main" {
			a.State = "idle"
		}
	}
}

// LastAnswer is the main agent's last message.
func (s *State) LastAnswer() string { return s.last }

// Text adds a streamed piece of the main agent's answer.
func (s *State) Text(delta string) { s.Streaming += delta }

func finalState(status string) string {
	switch status {
	case "completed":
		return "done"
	case "cancelled", "interrupted":
		return "interrupted"
	}
	return "failed"
}

// Summary is a tool result in one line (contracts/screen.md); the whole output stays in the log.
func Summary(tool, status, output string) string {
	output = strings.TrimSpace(output)
	if status != "succeeded" && status != "completed" {
		return status + ": " + firstLine(output)
	}
	var items []json.RawMessage
	switch tool {
	case "read_file":
		if n := strings.Count(output, "\n") + 1; n != 1 {
			return fmt.Sprintf("%d lines", n)
		}
		return "1 line"
	case "search", "list_files":
		_ = json.Unmarshal([]byte(output), &items)
		noun := map[string]string{"search": "match", "list_files": "file"}[tool]
		if len(items) != 1 {
			noun = map[string]string{"search": "matches", "list_files": "files"}[tool]
		}
		return fmt.Sprintf("%d %s", len(items), noun)
	case "shell":
		if output == "" {
			return "done"
		}
		lines := strings.Split(output, "\n")
		return lines[len(lines)-1]
	}
	if output == "" {
		return "done"
	}
	return firstLine(output)
}

func firstLine(text string) string {
	line, rest, _ := strings.Cut(text, "\n")
	if rest != "" {
		line += " …"
	}
	return line
}

func seconds(d time.Duration) string { return fmt.Sprintf("%.1fs", d.Seconds()) }

func elapsed(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

// MainArgument is the one argument that says what a tool call does (contracts/screen.md).
func MainArgument(tool string, input map[string]any) string {
	key := map[string]string{"read_file": "path", "search": "query", "list_files": "glob", "shell": "command", "edit_file": "path", "web_fetch": "url"}[tool]
	if tool == "delegate" {
		key = "role"
		if role, _ := input["role"].(string); role == "" {
			key = "team"
		}
	}
	if value, ok := input[key].(string); ok {
		return value
	}
	for _, name := range []string{"path", "query", "command", "url", "team", "flow", "task", "question", "goal"} { // other tools: a text field
		if value, ok := input[name].(string); ok {
			return value
		}
	}
	return ""
}

func shortTokens(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprint(n)
}
