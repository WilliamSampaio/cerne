package skills

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

// defaultAlways are the skills active without the person asking. Empty: in spec 046's measurement ponytail doubled
// the input tokens and solved no more tasks.
var defaultAlways []string

// Active is an always-active skill: its text goes in the instructions of every agent that writes (spec 046).
type Active struct {
	Skill
	Text string // the SKILL.md without its header
}

// choice is the person's skills.json; it wins over defaultAlways.
type choice struct {
	SchemaVersion int      `json:"schema_version"`
	Always        []string `json:"always"`
	Never         []string `json:"never"`
}

func readChoice(path string) (choice, error) {
	c := choice{SchemaVersion: 1, Always: []string{}, Never: []string{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	var saved choice
	if err := json.Unmarshal(data, &saved); err != nil {
		return c, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	if saved.SchemaVersion != 1 {
		return c, fmt.Errorf("%s has schema_version %d; this Cerne reads 1", path, saved.SchemaVersion)
	}
	c.Always, c.Never = append(c.Always, saved.Always...), append(c.Never, saved.Never...)
	return c, nil
}

func (c choice) names() []string {
	var names []string
	for _, name := range slices.Concat(defaultAlways, c.Always) {
		if !slices.Contains(c.Never, name) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// LoadActive returns the always-active skills, in the order they were turned on, and what to warn about: an unreadable
// file leaves Cerne's default, and a skill that is missing or refused stays out.
func LoadActive(path string, dirs []string) ([]Active, []error) {
	var problems []error
	c, err := readChoice(path)
	if err != nil {
		problems = append(problems, err)
	}
	var active []Active
	for _, name := range c.names() {
		skill, text, err := load(name, dirs)
		if err != nil {
			problems = append(problems, fmt.Errorf("always-active skill left out: %w", err))
			continue
		}
		active = append(active, Active{Skill: skill, Text: body(text)})
	}
	return active, problems
}

// SetAlways saves the person's choice to have a skill always active, or never. Turning on needs the skill to exist;
// turning off takes also one that is gone but still chosen.
func SetAlways(path, name string, on bool, dirs []string) error {
	c, err := readChoice(path)
	if err != nil {
		return err // never replace a file that could not be read
	}
	if _, err := Find(name, dirs); err != nil && (on || !slices.Contains(c.Always, name)) {
		return err
	}
	from, to := &c.Always, &c.Never
	if on {
		from, to = to, from
	}
	*from = slices.DeleteFunc(*from, func(n string) bool { return n == name })
	if !slices.Contains(*to, name) {
		*to = append(*to, name)
	}
	dir := filepath.Dir(path)
	for _, folder := range []string{filepath.Dir(dir), dir} { // ~/.cerne is missing on a new computer
		if err := privatefile.EnsureDir(folder); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return privatefile.Write(path, append(data, '\n'))
}

// body is a SKILL.md without its header.
func body(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if rest, ok := strings.CutPrefix(text, "---\n"); ok {
		if _, after, ok := strings.Cut(rest, "\n---\n"); ok {
			text = after
		}
	}
	return strings.TrimSpace(text)
}
