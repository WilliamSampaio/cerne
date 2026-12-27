// Package skills finds the SKILL.md files a role lists (spec 036, FR-018).
package skills

import (
	"errors"
	"fmt"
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
}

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

// Find looks for <dir>/<name>/SKILL.md in each folder and returns the first valid one.
func Find(name string, dirs []string) (Skill, error) {
	for _, dir := range dirs {
		path, err := resolve(dir, name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Skill{}, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return Skill{}, err
		}
		skill := Skill{Name: name, Path: path}
		skill.Description = header(string(data))["description"]
		if skill.Description == "" {
			return Skill{}, fmt.Errorf("skill %s has no description in %s", name, path)
		}
		return skill, nil
	}
	return Skill{}, fmt.Errorf("skill %s %w", name, ErrNotFound)
}

// List returns the valid skills of the folders, in search order; a name in two folders shows once, as Find resolves it.
func List(dirs []string) []Skill {
	var list []Skill
	seen := map[string]bool{}
	for _, dir := range dirs {
		entries, _ := os.ReadDir(dir) // a missing folder has no skills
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
	return list
}

// Read returns the whole SKILL.md, for load_skill.
func Read(name string, dirs []string) (string, error) {
	skill, err := Find(name, dirs)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(skill.Path)
	return string(data), err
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
