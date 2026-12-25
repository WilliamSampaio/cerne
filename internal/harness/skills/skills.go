// Package skills finds the SKILL.md files a role lists (spec 036, FR-018).
package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const maxSkillSize = 256 << 10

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
	return Skill{}, fmt.Errorf("skill %s not found", name)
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
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if key, value, ok := strings.Cut(line, ":"); ok && line == strings.TrimLeft(line, " \t") {
			values[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return values
}
