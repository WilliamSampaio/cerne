package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/roles"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/skills"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tui"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
	"github.com/WilliamSampaio/cerne-cli/internal/skillinstall"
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

// message turns a typed line into the message to send, with its skill. active are the skills already in the agent's
// instructions: they are not sent again. Show the notice, if any; an empty text means there is nothing to send.
func (s *skillInput) message(line string, dirs, active []string) (skill *session.SkillUse, text, notice string) {
	skill, text, err := findSkill(line, dirs)
	switch {
	case err != nil:
		return nil, "", "error: " + err.Error()
	case skill != nil && slices.Contains(active, skill.Name):
		notice = "Skill " + skill.Name + " is already active in this conversation."
		if text == "" {
			return nil, "", notice
		}
		skill = s.pending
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
	return skill, text, notice
}

// skillCommands are the installed skills as entries of the "$" menu.
func skillCommands(dirs []string) []tui.Command {
	var list []tui.Command
	for _, skill := range skills.List(dirs) {
		list = append(list, tui.Command{Name: "$" + skill.Name, Args: "TEXT", Description: skill.Description})
	}
	return list
}

func agentSkillsPath(home string) string {
	return filepath.Join(openai.NewStore(home).Root, "skills.json")
}

// writerSkills names the skills an agent has in its instructions: the always-active ones, only with access write.
func writerSkills(access string, always []skills.Active) []string {
	names := []string{}
	if access == "write" {
		for _, skill := range always {
			names = append(names, skill.Name)
		}
	}
	return names
}

// loggedSkills are the always-active skills a session started with, which its instructions keep on --resume.
func loggedSkills(path string) []string {
	events, _, _ := session.Read(path)
	var started struct {
		Always []string `json:"always_skills"`
	}
	if len(events) > 0 {
		_ = json.Unmarshal(events[0].Data, &started)
	}
	return started.Always
}

// upcomingSkills are the always-active skills of the conversation that the next message will open.
func upcomingSkills(home string, options agentOptions, workRoot string, dirs []string) []string {
	root := openai.NewStore(home).Root
	if options.resumeID != "" {
		return loggedSkills(filepath.Join(root, "sessions", options.resumeID+".jsonl"))
	}
	role, _ := roles.Load(workRoot, filepath.Join(root, "roles")).Find(options.role)
	always, _ := skills.LoadActive(agentSkillsPath(home), dirs) // opening the session warns
	return writerSkills(role.Access, always)
}

// alwaysText is the line about the always-active skills, or "" without any.
func alwaysText(home string, always []skills.Active) string {
	var list []string
	total := 0
	for _, skill := range always {
		total += len(skill.Text)
		list = append(list, fmt.Sprintf("%s (%s, %s)", skill.Name, skill.Origin(home), kilobytes(len(skill.Text))))
	}
	if len(list) == 0 {
		return ""
	}
	text := "Always-active skills for agents that write: " + strings.Join(list, ", ")
	if len(list) > 1 {
		text += "; " + kilobytes(total) + " in all"
	}
	return text
}

func kilobytes(size int) string { return fmt.Sprintf("%.1f KB", float64(size)/1000) }

// runAgentSkills lists the skills a session started here would find, or changes which are always active (spec 046).
func runAgentSkills(args []string, stdout, stderr io.Writer, home string) int {
	jsonOutput, on, name := false, false, ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			jsonOutput = true
		case "--always", "--never":
			if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				fmt.Fprintln(stderr, "error:", args[i], "needs a skill name")
				return 2
			}
			if name != "" {
				fmt.Fprintln(stderr, "error: use --always or --never once, with one skill")
				return 2
			}
			on, name = args[i] == "--always", strings.TrimPrefix(args[i+1], "$")
			i++
		default:
			fmt.Fprintln(stderr, "error: unknown agent skills option", args[i])
			return 2
		}
	}
	contextResult, err := agentContext(context.Background(), mustCWD(), "")
	if err != nil {
		contextResult = wsctx.Result{Mode: "generic", CWD: mustCWD()}
	}
	dirs, path := skills.Dirs(agentWorkRoot(contextResult), home), agentSkillsPath(home)
	if name != "" {
		if err := skills.SetAlways(path, name, on, dirs); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			if errors.Is(err, skills.ErrNotFound) {
				return 3
			}
			return 1
		}
	}
	always, problems := skills.LoadActive(path, dirs)
	isAlways := func(name string) bool {
		return slices.ContainsFunc(always, func(a skills.Active) bool { return a.Name == name })
	}
	warnings := []string{}
	for _, problem := range problems {
		warnings = append(warnings, problem.Error())
	}
	if jsonOutput {
		list := []map[string]any{}
		for _, skill := range skills.List(dirs) {
			entry := map[string]any{"name": skill.Name, "origin": skill.Origin(home), "path": skill.Path, "size": skill.Size, "always": isAlways(skill.Name), "description": skill.Description}
			if pinned, ok := skillinstall.ThirdParty(skill.Name); ok && skill.Dir == "" {
				entry["author"], entry["version"], entry["license"], entry["source"] = pinned.Author(), pinned.Version, pinned.License, pinned.Origin
			}
			list = append(list, entry)
		}
		if newCommandOutput(stdout, stderr, outputOptions{JSON: true}).Result(map[string]any{"schema_version": 1, "skills": list, "warnings": warnings}) != nil {
			return 1
		}
		return 0
	}
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "warning:", warning)
	}
	if name != "" {
		if on {
			fmt.Fprintf(stdout, "Skill %s is always active for agents that write, from the next session.\n", name)
		} else {
			fmt.Fprintf(stdout, "Skill %s is no longer always active, from the next session. $%s still calls it.\n", name, name)
		}
		if text := alwaysText(home, always); text != "" {
			fmt.Fprintln(stdout, text+", sent with every request.")
		}
		return 0
	}
	table := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, "NAME\tORIGIN\tSIZE\tALWAYS\tDESCRIPTION")
	var credits []string
	for _, skill := range skills.List(dirs) {
		state := "no"
		if isAlways(skill.Name) {
			state = "yes"
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", skill.Name, skill.Origin(home), kilobytes(skill.Size), state, shortDescription(skill.Description))
		if pinned, ok := skillinstall.ThirdParty(skill.Name); ok && skill.Dir == "" {
			credits = append(credits, fmt.Sprintf("Built in: %s %s by %s, %s license, %s", skill.Name, pinned.Version, pinned.Author(), pinned.License, pinned.Origin))
		}
	}
	table.Flush()
	for _, credit := range credits {
		fmt.Fprintln(stdout, credit)
	}
	return 0
}

// shortDescription keeps a skill's description on one line of a list.
func shortDescription(text string) string {
	if runes := []rune(text); len(runes) > 100 {
		return string(runes[:99]) + "…"
	}
	return text
}
