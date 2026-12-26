// Package tui is the terminal screen of cerne agent (spec 043). It shows what the harness already produces: the
// session's events, the flow board and the questions waiting for the person. It holds no harness rule.
package tui

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
)

// outputLines is how much of a tool's output the detail keeps; the whole output stays in the log.
const outputLines = 5

// Entry is one message of the conversation with the main agent.
type Entry struct {
	Who  string // "you" or the main agent's role
	Text string
}

// Agent is one row of the agents panel: the main agent, a subagent or a team run.
type Agent struct {
	ID, Role string
	Team     string // the team a member works in, or the team of a team run
	Depth    int
	State    string // running, idle (main between turns), done, failed, interrupted
	Tokens   int
	Detail   []string // the agent's text and tool calls, in log order
	run      bool     // a team run, not an agent
}

// Label names the row for the person: a role or a team, never a log ID.
func (a *Agent) Label() string {
	if a.run {
		return "team " + a.Team
	}
	if a.Role == "" {
		return "agent"
	}
	return a.Role
}

// State is everything the screen shows, rebuilt from events alone (SC-005).
type State struct {
	Conversation []Entry
	Agents       []*Agent
	Tokens       int
	Streaming    string // the main agent's answer while it streams; replaced by the logged text
	byID         map[string]*Agent
}

func (s *State) agent(id string) *Agent {
	if id == "" {
		id = "main" // spec 035 logs leave main's events without an agent
	}
	if s.byID == nil {
		s.byID = map[string]*Agent{}
	}
	a, ok := s.byID[id]
	if !ok {
		a = &Agent{ID: id, State: "running"}
		s.byID[id] = a
		s.Agents = append(s.Agents, a)
	}
	return a
}

// Agent returns the row of id, or nil.
func (s *State) Agent(id string) *Agent { return s.byID[id] }

// Apply folds one event into the state. Unknown events and malformed data are ignored: the log is the truth, the
// screen only shows it.
func (s *State) Apply(event session.Event) {
	var data struct {
		Role, Text, Status, Name, Output, Run, Team string
		CallID                                      string `json:"call_id"`
		FinalText                                   string `json:"final_text"`
		Depth                                       int
		Input                                       map[string]any
		Usage                                       struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		}
		Delivery struct{ Status string }
		Items    []struct {
			Type, Text, Name string
			Arguments        json.RawMessage
		}
	}
	_ = json.Unmarshal(event.Data, &data)
	a := s.agent(event.Agent)
	switch event.Type {
	case "session_started", "session_resumed":
		if data.Role != "" {
			a.Role = data.Role
		}
		a.State = "running"
	case "subagent_started":
		a.Role, a.Depth, a.State = data.Role, data.Depth, "running"
		if t := s.byID[data.CallID]; t != nil && t.run { // a team member: its call is the team run
			a.Team, a.Depth = t.Team, t.Depth+1
		}
	case "subagent_finished":
		a.State = finalState(data.Status)
	case "subagent_interrupted":
		a.State = "interrupted"
	case "team_started":
		t := s.agent(data.Run)
		t.Team, t.Depth, t.State, t.run = data.Team, a.Depth+1, "running", true
		s.Conversation = append(s.Conversation, Entry{Text: "Team " + data.Team + " started. Tab shows its agents."})
	case "team_delivered":
		s.agent(data.Run).State = finalState(data.Delivery.Status)
	case "team_interrupted":
		s.agent(data.Run).State = "interrupted"
	case "user_message":
		if a.ID == "main" {
			a.State = "running"
			s.Conversation = append(s.Conversation, Entry{Who: "you", Text: data.Text})
		}
	case "turn_finished":
		if a.ID == "main" {
			a.State = "idle"
		}
	case "model_response":
		tokens := data.Usage.InputTokens + data.Usage.OutputTokens
		a.Tokens += tokens
		s.Tokens += tokens
		for _, item := range data.Items {
			switch item.Type {
			case "message":
				a.Detail = append(a.Detail, item.Text)
				if a.ID == "main" {
					s.Streaming = ""
					s.Conversation = append(s.Conversation, Entry{Who: a.Label(), Text: item.Text})
				}
			case "tool_call":
				var input map[string]any
				_ = json.Unmarshal(item.Arguments, &input)
				a.Detail = append(a.Detail, "→ "+item.Name+" "+MainArgument(item.Name, input))
			}
		}
	case "tool_call_finished":
		a.Detail = append(a.Detail, "  "+data.Status+": "+firstLines(data.Output, outputLines))
	}
}

// Activity says what is working now, so the person knows whether to wait or to type; empty when nothing is.
func (s *State) Activity() string {
	for i := len(s.Agents) - 1; i >= 0; i-- {
		a := s.Agents[i]
		if a.State != "running" || a.run || a.ID == "main" {
			continue
		}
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

// Output adds what the command printed (reports, errors) to the conversation, joined until the agent speaks again.
func (s *State) Output(text string) {
	if n := len(s.Conversation); n > 0 && s.Conversation[n-1].Who == "" {
		s.Conversation[n-1].Text += text
		return
	}
	s.Conversation = append(s.Conversation, Entry{Text: text})
}

// LastAnswer is the main agent's last message.
func (s *State) LastAnswer() string {
	for i := len(s.Conversation) - 1; i >= 0; i-- {
		if who := s.Conversation[i].Who; who != "" && who != "you" {
			return s.Conversation[i].Text
		}
	}
	return ""
}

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
	for _, name := range []string{"path", "query", "command", "url", "task", "question"} { // other tools: a text field
		if value, ok := input[name].(string); ok {
			return value
		}
	}
	return ""
}

func firstLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[:n], "\n") + fmt.Sprintf("\n… %d more lines in the log", len(lines)-n)
}
