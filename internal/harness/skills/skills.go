// Package skills finds the SKILL.md files a role lists (spec 036, FR-018).
package skills

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const maxSkillSize = 256 << 10

// ErrNotFound: no folder has a skill of that name, unlike a skill that is there and refused.
var ErrNotFound = errors.New("not found")

// Skill is a SKILL.md found for a role.
type Skill struct {
	Name, Description, Path string
	Dir                     string // the skills folder it was found in; empty when built in
	Size                    int    // bytes of the SKILL.md
}

// Builtin has the skills that come in the binary, each with its license, unchanged from its origin (spec 046).
//
//go:embed builtin/*/SKILL.md builtin/*/LICENSE
var Builtin embed.FS

// Dirs are the skill folders in search order: the working root's, then the person's.
func Dirs(workRoot, home string) []string {
	var dirs []string
	if workRoot != "" {
		dirs = append(dirs, filepath.Join(workRoot, ".agents", "skills"))
	}
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".agents", "skills"))
	}
	return dirs
}

// Origin is where the skill comes from: builtin, user (the person's folder) or project.
func (s Skill) Origin(home string) string {
	switch s.Dir {
	case "":
		return "builtin"
	case filepath.Join(home, ".agents", "skills"):
		return "user"
	}
	return "project"
}

// Find looks for <dir>/<name>/SKILL.md in each folder, then among the built-in ones, and returns the first.
func Find(name string, dirs []string) (Skill, error) {
	skill, _, err := load(name, dirs)
	return skill, err
}

// Read returns the whole SKILL.md, for load_skill.
func Read(name string, dirs []string) (string, error) {
	_, text, err := load(name, dirs)
	return text, err
}

// load finds a skill and its text. A skill that is there and refused is an error, never the built-in of that name.
func load(name string, dirs []string) (Skill, string, error) {
	for _, dir := range dirs {
		path, err := resolve(dir, name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Skill{}, "", err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return Skill{}, "", err
		}
		return newSkill(name, path, dir, data)
	}
	if data, err := Builtin.ReadFile("builtin/" + name + "/SKILL.md"); err == nil {
		return newSkill(name, "builtin:"+name, "", data)
	}
	return Skill{}, "", fmt.Errorf("skill %s %w", name, ErrNotFound)
}

func newSkill(name, path, dir string, data []byte) (Skill, string, error) {
	skill := Skill{Name: name, Path: path, Dir: dir, Size: len(data), Description: header(string(data))["description"]}
	if skill.Description == "" {
		return Skill{}, "", fmt.Errorf("skill %s has no description in %s", name, path)
	}
	return skill, string(data), nil
}

// List returns the valid skills of the folders, in search order, then the built-in ones; a name in two places shows
// once, as Find resolves it.
func List(dirs []string) []Skill {
	var list []Skill
	seen := map[string]bool{}
	add := func(entries []fs.DirEntry) {
		for _, entry := range entries {
			if seen[entry.Name()] {
				continue
			}
			seen[entry.Name()] = true
			if skill, err := Find(entry.Name(), dirs); err == nil {
				list = append(list, skill)
			}
		}
	}
	for _, dir := range dirs {
		entries, _ := os.ReadDir(dir) // a missing folder has no skills
		add(entries)
	}
	entries, _ := Builtin.ReadDir("builtin")
	add(entries)
	return list
}

// resolve refuses a SKILL.md that leaves the skills folder, also through a link, or is too large.
func resolve(dir, name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\.`) {
		return "", fmt.Errorf("invalid skill name %q", name)
	}
	path := filepath.Join(dir, name, "SKILL.md")
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(root, resolved); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("skill %s points outside %s", name, dir)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if info.Size() > maxSkillSize {
		return "", fmt.Errorf("skill %s is larger than 256 KiB", name)
	}
	return resolved, nil
}

func header(text string) map[string]string {
	values := map[string]string{}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return values
	}
	block := "" // the key whose value is a YAML block (> or |), on the indented lines under it
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if block != "" && line != strings.TrimLeft(line, " \t") {
			values[block] = strings.TrimSpace(values[block] + " " + strings.TrimSpace(line))
			continue
		}
		if key, value, ok := strings.Cut(line, ":"); ok && line == strings.TrimLeft(line, " \t") {
			key, value, block = strings.TrimSpace(key), strings.TrimSpace(value), ""
			if slices.Contains([]string{">", ">-", ">+", "|", "|-", "|+"}, value) {
				value, block = "", key
			}
			values[key] = strings.Trim(value, `"'`)
		}
	}
	return values
}
