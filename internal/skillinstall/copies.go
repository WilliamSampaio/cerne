package skillinstall

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

type Copy struct {
	Path    string
	Version string
	State   SkillState
	Managed bool
}

type SkillState string

const (
	SkillAbsent    SkillState = "absent"
	SkillCurrent   SkillState = "current"
	SkillOutdated  SkillState = "outdated"
	SkillUnmanaged SkillState = "unmanaged"
)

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
					copy.State = SkillOutdated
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
	if !SupportsSkill(agent, skill) {
		return ""
	}
	data, err := embeddedPackage.ReadFile("bundle/" + manifestFile)
	if err != nil {
		return ""
	}
	var doc manifest
	if json.Unmarshal(data, &doc) != nil {
		return ""
	}
	return doc.Version
}

func intact(path, agent, skill string, marker marker) bool {
	if entry, ok := thirdPartySkills[skill]; ok {
		if marker.Version != entry.Version || marker.Origin != entry.Origin || marker.Revision != entry.Revision {
			return false
		}
		digest, err := contentDigest(path, marker.Files)
		return err == nil && digest == entry.Digest
	}
	data, err := embeddedPackage.ReadFile("bundle/" + manifestFile)
	if err != nil {
		return false
	}
	var doc manifest
	if json.Unmarshal(data, &doc) != nil || marker.Version != doc.Version {
		return false
	}
	for _, entry := range doc.Skills {
		if entry.ID != skill {
			continue
		}
		root := "bundle/" + entry.Source
		var files []string
		if fs.WalkDir(embeddedPackage, root, func(name string, item fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !item.IsDir() {
				files = append(files, name[len(root)+1:])
			}
			return nil
		}) != nil || len(files) != len(marker.Files) {
			return false
		}
		for _, file := range files {
			if !containsFile(marker.Files, file) {
				return false
			}
			want, e1 := embeddedPackage.ReadFile(root + "/" + file)
			got, e2 := os.ReadFile(filepath.Join(path, filepath.FromSlash(file)))
			if e1 != nil || e2 != nil || string(want) != string(got) {
				return false
			}
		}
		return true
	}
	return false
}

// InspectAt reads the workspace copy when root is nonempty, otherwise the machine copy.
func InspectAt(home, root, agent, skill string) (SkillState, error) {
	if root == "" {
		if !SupportsSkill(agent, skill) {
			return "", ErrInvalidAgent
		}
		copy := machineCopy(home, agent, skill)
		if copy.State == SkillOutdated && !copy.Managed {
			return SkillUnmanaged, nil
		}
		return copy.State, nil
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
