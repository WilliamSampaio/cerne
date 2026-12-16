package skillinstall

import (
	"errors"
	"os"
	"path/filepath"
)

type Copy struct {
	Path    string
	Version string
	State   SkillState
	Managed bool
}

func machineCopy(home, agent, skill string) Copy {
	destination, err := TargetPath(home, agent, skill)
	if err != nil {
		return Copy{State: SkillUnmanaged}
	}
	paths := []string{destination}
	if agent == "codex" || agent == "antigravity" {
		paths = append(paths, filepath.Join(home, ".agents", "skills", skill))
	}
	minimum := wantedVersion(agent, skill)
	for _, path := range paths {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}
		copy := Copy{Path: path, State: SkillUnmanaged}
		marker, exists, err := readMarkerAt(path, agent, path != destination)
		if err == nil && exists && marker.Skill == skill {
			copy.Managed, copy.Version = true, marker.Version
			if atLeast(marker.Version, minimum) {
				if marker.Version != minimum || intact(path, agent, skill, marker) {
					copy.State = SkillCurrent
				} else {
					copy.State = SkillUnmanaged
				}
			} else {
				copy.State = SkillOutdated
			}
			return copy
		}
		name, version := skillIdentity(filepath.Join(path, "SKILL.md"))
		if name == skill && validSemver(version) {
			copy.Version = version
			if atLeast(version, minimum) {
				copy.State = SkillCurrent
			} else {
				copy.State = SkillOutdated
			}
		}
		return copy
	}
	return Copy{State: SkillAbsent}
}

func wantedVersion(agent, skill string) string {
	if entry, ok := thirdPartySkills[skill]; ok {
		return entry.Version
	}
	pkg, err := loadOfficialPackage("", agent, skill)
	if err != nil {
		return ""
	}
	defer os.RemoveAll(pkg.Root)
	return pkg.Version
}

func intact(path, agent, skill string, marker marker) bool {
	if entry, ok := thirdPartySkills[skill]; ok {
		if marker.Version != entry.Version || marker.Origin != entry.Origin || marker.Revision != entry.Revision {
			return false
		}
		digest, err := contentDigest(path, marker.Files)
		return err == nil && digest == entry.Digest
	}
	pkg, err := loadOfficialPackage("", agent, skill)
	if err != nil {
		return false
	}
	defer os.RemoveAll(pkg.Root)
	return marker.Version == pkg.Version && managedContentEqual(path, pkg, marker)
}

// InspectAt reads the workspace copy when root is nonempty, otherwise the machine copy.
func InspectAt(home, root, agent, skill string) (SkillState, error) {
	if root == "" {
		if !SupportsSkill(agent, skill) {
			return "", ErrInvalidAgent
		}
		return machineCopy(home, agent, skill).State, nil
	}
	path, err := WorkspacePath(root, agent, skill)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return SkillAbsent, nil
	}
	marker, exists, err := readMarkerAt(path, agent, agent != "claude")
	if err != nil || !exists || marker.Skill != skill {
		return SkillUnmanaged, nil
	}
	if marker.Version != wantedVersion(agent, skill) && atLeast(marker.Version, wantedVersion(agent, skill)) {
		return SkillCurrent, nil
	}
	if intact(path, agent, skill, marker) {
		return SkillCurrent, nil
	}
	return SkillOutdated, nil
}
