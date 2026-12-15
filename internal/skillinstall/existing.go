package skillinstall

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// existingCopy is a third-party skill the agent can already load and Cerne did not install.
type existingCopy struct {
	Path    string
	Version string // empty when the copy declares no valid version
}

// findExisting looks for the user's own copies where agent loads user skills. Symbolic links are
// followed, as the agents do, because the copies are only read. A copy that is at least minimum
// wins; otherwise the first one found is returned.
func findExisting(home, agent, skill, destination, minimum string) (existingCopy, bool) {
	paths := []string{destination}
	if agent == "codex" || agent == "antigravity" {
		// Folder shared by agents; Claude does not read it.
		paths = append(paths, filepath.Join(home, ".agents", "skills", skill))
	}
	var first existingCopy
	found := false
	for _, path := range paths {
		name, version := skillIdentity(filepath.Join(path, "SKILL.md"))
		if name != skill {
			continue
		}
		if !validSemver(version) {
			version = ""
		}
		candidate := existingCopy{Path: path, Version: version}
		if version != "" && atLeast(version, minimum) {
			return candidate, true
		}
		if !found {
			first, found = candidate, true
		}
	}
	return first, found
}

// skillIdentity reads name and metadata.version from the SKILL.md front matter. It covers the plain
// scalars the Agent Skills format uses for both fields, not YAML in general.
func skillIdentity(path string) (name, version string) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", ""
	}
	file, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 64<<10))
	if err != nil {
		return "", ""
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if strings.TrimRight(lines[0], " ") != "---" {
		return "", ""
	}
	section := ""
	for _, line := range lines[1:] {
		if strings.TrimRight(line, " ") == "---" {
			return name, version
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value, _, _ = strings.Cut(value, " #")
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if key == strings.TrimSpace(key) {
			section = key
			if key == "name" {
				name = value
			}
		} else if section == "metadata" && strings.TrimSpace(key) == "version" {
			version = value
		}
	}
	return "", "" // unterminated front matter
}

// atLeast compares valid semantic versions. minimum must not be a prerelease, so a prerelease with
// the same numbers is older.
func atLeast(version, minimum string) bool {
	version, _, _ = strings.Cut(version, "+")
	minimum, _, _ = strings.Cut(minimum, "+")
	core, _, prerelease := strings.Cut(version, "-")
	have, want := strings.Split(core, "."), strings.Split(minimum, ".")
	for i := range want {
		if len(have[i]) != len(want[i]) {
			return len(have[i]) > len(want[i])
		}
		if have[i] != want[i] {
			return have[i] > want[i]
		}
	}
	return !prerelease
}
