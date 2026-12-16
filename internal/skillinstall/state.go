package skillinstall

import (
	"errors"
	"os"
)

type SkillState string

const (
	SkillAbsent    SkillState = "absent"
	SkillCurrent   SkillState = "current"
	SkillOutdated  SkillState = "outdated"
	SkillUnmanaged SkillState = "unmanaged"
)

// Inspect reports the local installation state without modifying the agent's home.
func Inspect(home, agent, skill string) (SkillState, error) {
	destination, err := TargetPath(home, agent, skill)
	if err != nil {
		return "", err
	}
	_, statErr := os.Lstat(destination)
	if errors.Is(statErr, os.ErrNotExist) {
		if entry, ok := thirdPartySkills[skill]; ok {
			if _, found := findExisting(home, agent, skill, destination, entry.Version); found {
				return SkillUnmanaged, nil
			}
		}
		return SkillAbsent, nil
	}
	if statErr != nil {
		return SkillUnmanaged, nil
	}
	current, exists, err := readMarker(destination, agent)
	if err != nil || !exists || current.Skill != skill || current.Package != packageName(skill) {
		return SkillUnmanaged, nil
	}
	if entry, ok := thirdPartySkills[skill]; ok {
		if atLeast(current.Version, entry.Version) && current.Version != entry.Version {
			return SkillCurrent, nil
		}
		if current.Version != entry.Version || current.Origin != entry.Origin || current.Revision != entry.Revision {
			return SkillOutdated, nil
		}
		digest, err := contentDigest(destination, current.Files)
		if err != nil || digest != entry.Digest {
			return SkillOutdated, nil
		}
		return SkillCurrent, nil
	}
	pkg, err := loadOfficialPackage("", agent, skill)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(pkg.Root)
	if atLeast(current.Version, pkg.Version) && current.Version != pkg.Version {
		return SkillCurrent, nil
	}
	if current.Version == pkg.Version && managedContentEqual(destination, pkg, current) {
		return SkillCurrent, nil
	}
	return SkillOutdated, nil
}
