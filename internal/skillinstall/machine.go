package skillinstall

import (
	"errors"
	"os"
	"path/filepath"
)

// Installed is a skill Cerne installed in an agent profile.
type Installed struct {
	Runtime, Skill, Path string
	State                InstalledState
}

type InstalledState string

const (
	// InstalledIntact has exactly the content this version of Cerne installs.
	InstalledIntact InstalledState = "intact"
	// InstalledOther came from another version of Cerne, so its content cannot be compared.
	InstalledOther InstalledState = "other-version"
	// InstalledChanged was edited or has files Cerne did not install.
	InstalledChanged InstalledState = "changed"
)

var ErrInstalledChanged = errors.New("skill changed since it was inspected")

// MachineInstalled lists the marked copies in the agent profiles. Unmarked skills are never listed.
func MachineInstalled(home string) []Installed {
	var found []Installed
	for _, runtime := range []string{"claude", "codex", "antigravity"} {
		for _, skill := range SupportedSkills(runtime) {
			path, err := TargetPath(home, runtime, skill)
			if err != nil {
				continue
			}
			if state, ok := installedState(path, runtime, skill); ok {
				found = append(found, Installed{Runtime: runtime, Skill: skill, Path: path, State: state})
			}
		}
	}
	return found
}

func installedState(path, runtime, skill string) (InstalledState, bool) {
	marker, exists, err := readMarkerAt(path, runtime, false)
	if err != nil || !exists || marker.Skill != skill {
		return "", false
	}
	managed := fileSet(marker.Files)
	extra := false
	err = filepath.WalkDir(path, func(file string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(path, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		extra = extra || !entry.Type().IsRegular() || rel != ".cerne-install.json" && !managed[rel]
		return nil
	})
	switch {
	case err != nil || extra:
		return InstalledChanged, true
	case intact(path, runtime, skill, marker):
		return InstalledIntact, true
	case marker.Version != wantedVersion(runtime, skill):
		return InstalledOther, true
	default:
		return InstalledChanged, true
	}
}

// RemoveInstalled deletes a listed copy, unless it changed since it was listed.
func RemoveInstalled(item Installed) error {
	if state, ok := installedState(item.Path, item.Runtime, item.Skill); !ok || state != item.State || state == InstalledChanged {
		return ErrInstalledChanged
	}
	return os.RemoveAll(item.Path)
}
