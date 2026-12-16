package skillinstall

import (
	"os"
	"path/filepath"
	"strings"
)

type Offer struct {
	Name        string
	Description string
	Path        string // absolute SKILL.md
	Directory   string // all skill files are made readable through adapter references
	Files       []string
}

// Offers lists only copies whose marker and bytes match this binary's pinned skills.
// An unreadable or changed copy is silently ignored.
func Offers(home, root, agent string) []Offer {
	paths := []string{filepath.Join(root, ".claude", "skills"), filepath.Join(root, ".agents", "skills")}
	for _, other := range []string{"claude", "codex", "antigravity"} {
		if other == agent {
			continue
		}
		path, err := TargetPath(home, other, GitWorkflowSkill)
		if err == nil {
			paths = append(paths, filepath.Dir(path))
		}
	}
	if agent != "codex" && agent != "antigravity" {
		paths = append(paths, filepath.Join(home, ".agents", "skills"))
	}
	seen := map[string]bool{}
	var offers []Offer
	for _, folder := range paths {
		for _, skill := range []string{SkillName, ProductDiscoverySkill, GitWorkflowSkill, RepoPolishSkill, PonytailSkill} {
			if seen[skill] || ownMachineCopy(home, agent, skill) {
				continue
			}
			path := filepath.Join(folder, skill)
			var m marker
			var exists bool
			for _, owner := range []string{"claude", "codex", "antigravity"} {
				m, exists, _ = readMarkerAt(path, owner, false)
				if exists {
					break
				}
			}
			if !exists || m.Skill != skill || m.Version != wantedVersion(supportedAgent(skill), skill) || !intact(path, supportedAgent(skill), skill, m) {
				continue
			}
			files, err := safeWalk(folder, skill)
			if err != nil || len(files) != len(m.Files)+1 || !containsFile(files, ".cerne-install.json") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(path, "SKILL.md"))
			if err != nil {
				continue
			}
			description := description(string(data))
			if description == "" {
				continue
			}
			absolute, err := filepath.Abs(path)
			if err != nil {
				continue
			}
			var paths []string
			for _, rel := range m.Files {
				paths = append(paths, filepath.Join(absolute, filepath.FromSlash(rel)))
			}
			offers = append(offers, Offer{Name: skill, Description: description, Path: filepath.Join(absolute, "SKILL.md"), Directory: absolute, Files: paths})
			seen[skill] = true
		}
	}
	return offers
}

func supportedAgent(skill string) string {
	if skill == SkillName || skill == ProductDiscoverySkill {
		return "codex"
	}
	return "antigravity"
}

func ownMachineCopy(home, agent, skill string) bool {
	path, err := TargetPath(home, agent, skill)
	if err == nil {
		if _, err := os.Stat(filepath.Join(path, "SKILL.md")); err == nil {
			return true
		}
	}
	if agent == "codex" || agent == "antigravity" {
		_, err := os.Stat(filepath.Join(home, ".agents", "skills", skill, "SKILL.md"))
		return err == nil
	}
	return false
}

func description(data string) string {
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	for i, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if strings.HasPrefix(line, "description:") {
			value := strings.TrimSpace(strings.TrimPrefix(line, "description:"))
			if value == ">" || value == ">-" || value == "|" || value == "|-" {
				var parts []string
				for _, next := range lines[i+2:] {
					if strings.TrimSpace(next) == "---" || next != "" && next[0] != ' ' {
						break
					}
					if part := strings.TrimSpace(next); part != "" {
						parts = append(parts, part)
					}
				}
				return strings.Join(parts, " ")
			}
			return strings.Trim(value, `"'`)
		}
	}
	return ""
}
