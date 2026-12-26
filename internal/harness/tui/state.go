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
	Depth    int
	State    string // running, done, failed, interrupted
	Tokens   int
	Detail   []string // the agent's text and tool calls, in log order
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
	case "subagent_finished":
		a.State = finalState(data.Status)
	case "subagent_interrupted":
		a.State = "interrupted"
	case "team_started":
		t := s.agent(data.Run)
		t.Role, t.Depth, t.State = "team "+data.Team, a.Depth+1, "running"
	case "team_delivered":
		s.agent(data.Run).State = finalState(data.Delivery.Status)
	case "team_interrupted":
		s.agent(data.Run).State = "interrupted"
	case "user_message":
		if a.ID == "main" {
			s.Conversation = append(s.Conversation, Entry{Who: "you", Text: data.Text})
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
					s.Conversation = append(s.Conversation, Entry{Who: a.Role, Text: item.Text})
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
