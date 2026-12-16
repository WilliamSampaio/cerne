package skillinstall

import (
	"errors"
	"path/filepath"
	"strings"
)

const (
	SkillName             = "cerne-context"
	ProductDiscoverySkill = "cerne-product-discovery"
	GitWorkflowSkill      = "cerne-git-workflow"
	PackageName           = "cerne-skills"
)

var ErrInvalidAgent = errors.New("invalid agent")

func SupportedRuntime(agent string) bool {
	return agent == "codex" || agent == "claude" || agent == "antigravity"
}

func SupportedSkill(skill string) bool {
	return skill == SkillName || skill == ProductDiscoverySkill || skill == GitWorkflowSkill || skill == RepoPolishSkill || skill == PonytailSkill
}

// SupportedSkills lists the portfolio for agent, official skills first.
func SupportedSkills(agent string) []string {
	switch agent {
	case "codex", "claude":
		return []string{SkillName, ProductDiscoverySkill, GitWorkflowSkill, RepoPolishSkill, PonytailSkill}
	case "antigravity":
		return []string{GitWorkflowSkill, RepoPolishSkill, PonytailSkill}
	default:
		return nil
	}
}

func SupportsSkill(runtime, skill string) bool {
	for _, supported := range SupportedSkills(runtime) {
		if skill == supported {
			return true
		}
	}
	return false
}

func TargetPath(home, runtime string, skill ...string) (string, error) {
	skillName := SkillName
	if len(skill) == 1 {
		skillName = skill[0]
	}
	if len(skill) > 1 || !SupportedSkill(skillName) {
		return "", errors.New("invalid skill")
	}
	if !SupportedRuntime(runtime) {
		return "", ErrInvalidAgent
	}
	if !SupportsSkill(runtime, skillName) {
		return "", ErrInvalidAgent
	}
	parts := map[string][]string{
		"codex":       {".codex", "skills", skillName},
		"claude":      {".claude", "skills", skillName},
		"antigravity": {".gemini", "config", "skills", skillName},
	}[runtime]
	target := filepath.Join(append([]string{home}, parts...)...)
	if inside, err := pathInside(home, target); err != nil || !inside {
		return "", errors.New("destination outside home")
	}
	return target, nil
}

// WorkspacePath is the copy loaded when an agent opens the workspace root.
func WorkspacePath(root, runtime, skill string) (string, error) {
	if !SupportsSkill(runtime, skill) {
		return "", ErrInvalidAgent
	}
	folder := ".agents"
	if runtime == "claude" {
		folder = ".claude"
	}
	return filepath.Join(root, folder, "skills", skill), nil
}

func pathInside(parent, child string) (bool, error) {
	parent, err := filepath.Abs(parent)
	if err != nil {
		return false, err
	}
	child, err = filepath.Abs(child)
	if err != nil {
		return false, err
	}
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false, err
	}
	return rel == "." || rel != ".." && !filepath.IsAbs(rel) && !strings.HasPrefix(rel, ".."+string(filepath.Separator)), nil
}
