package main

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/skills"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tui"
)

// errUnknownSkill is a "$name" that reads as a skill call but matches none: a typo must not reach the model.
var errUnknownSkill = errors.New("unknown skill")

// skillName is what reads as a skill call when no skill has the name; $50 and $HOME stay plain text.
var skillName = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// isAgentCommand tells whether line starts with a command of the conversation.
func isAgentCommand(line string) bool {
	name, _ := firstWord(line)
	return slices.ContainsFunc(agentCommands, func(c tui.Command) bool { return c.Name == name })
}

func firstWord(line string) (word, rest string) {
	if i := strings.IndexFunc(line, unicode.IsSpace); i >= 0 {
		return line[:i], strings.TrimSpace(line[i:])
	}
	return line, ""
}

// findSkill reads "$NAME text" as a skill and its text (spec 044). A nil skill without error means line is plain text.
func findSkill(line string, dirs []string) (*session.SkillUse, string, error) {
	word, text := firstWord(line)
	name, called := strings.CutPrefix(word, "$")
	if !called || name == "" || strings.ContainsAny(name, `/\.`) {
		return nil, line, nil
	}
	skill, err := skills.Find(name, dirs)
	if errors.Is(err, skills.ErrNotFound) {
		if skillName.MatchString(name) {
			return nil, line, fmt.Errorf("%w $%s; type $ or /help to see the installed skills", errUnknownSkill, name)
		}
		return nil, line, nil
	}
	if err != nil {
		return nil, line, err
	}
	content, err := skills.Read(name, dirs)
	if err != nil {
		return nil, line, err
	}
	return &session.SkillUse{Name: name, Path: skill.Path, Content: content}, text, nil
}

// skillInput holds the skill of a "$NAME" typed alone until the next message.
type skillInput struct{ pending *session.SkillUse }

// message turns a typed line into the message to send, with its skill. A notice means there is nothing to send: show it.
func (s *skillInput) message(line string, dirs []string) (skill *session.SkillUse, text, notice string) {
	skill, text, err := findSkill(line, dirs)
	switch {
	case err != nil:
		return nil, "", "error: " + err.Error()
	case skill == nil:
		skill = s.pending
	case text == "":
		notice = "Skill " + skill.Name + " goes with your next message."
		if s.pending != nil && s.pending.Name != skill.Name {
			notice = "Skill " + skill.Name + " replaces " + s.pending.Name + " and goes with your next message."
		}
		s.pending = skill
		return nil, "", notice
	}
	s.pending = nil
	return skill, text, ""
}

// skillCommands are the installed skills as entries of the "$" menu.
func skillCommands(dirs []string) []tui.Command {
	var list []tui.Command
	for _, skill := range skills.List(dirs) {
		list = append(list, tui.Command{Name: "$" + skill.Name, Args: "TEXT", Description: skill.Description})
	}
	return list
}
