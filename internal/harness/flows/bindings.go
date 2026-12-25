package flows

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

// ReadBindings reads the user's capability → team choices; a missing file is no bindings.
func ReadBindings(path string) (map[string]string, error) {
	bindings := map[string]string{}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return bindings, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &bindings); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	return bindings, nil
}

// WriteBindings saves the bindings as a private file, replaced in one step.
func WriteBindings(path string, bindings map[string]string) error {
	if err := privatefile.EnsureDir(filepath.Dir(path)); err != nil {
		return err
	}
	data, err := json.MarshalIndent(bindings, "", "  ")
	if err != nil {
		return err
	}
	return privatefile.Write(path, append(data, '\n'))
}

// Resolution is how each capability of a flow finds its team (FR-006).
type Resolution struct {
	Teams    map[string]string   // capability → team, settled
	Choices  map[string][]string // capability → candidate teams, when the person must choose
	Missing  []string            // capabilities no team declares
	Warnings []string            // bindings to teams that no longer exist or are invalid
}

// Candidates lists the teams that declare a capability, by name.
func Candidates(set teams.Set, capability string) []string {
	var out []string
	for _, team := range set.Teams {
		if slices.Contains(team.Capabilities, capability) {
			out = append(out, team.Name)
		}
	}
	sort.Strings(out)
	return out
}

// Resolve settles each capability: a saved binding, else the only team that declares it; several candidates are left
// for the person, none is missing.
func Resolve(flow Flow, set teams.Set, bindings map[string]string) Resolution {
	resolution := Resolution{Teams: map[string]string{}, Choices: map[string][]string{}}
	seen := map[string]bool{}
	for _, step := range flow.Steps {
		capability := step.Requires
		if seen[capability] {
			continue
		}
		seen[capability] = true
		if bound := bindings[capability]; bound != "" {
			if _, ok := set.Find(bound); ok {
				resolution.Teams[capability] = bound
				continue
			}
			resolution.Warnings = append(resolution.Warnings, fmt.Sprintf("binding %s → %s ignored: the team does not exist or is invalid", capability, bound))
		}
		switch candidates := Candidates(set, capability); len(candidates) {
		case 0:
			resolution.Missing = append(resolution.Missing, capability)
		case 1:
			resolution.Teams[capability] = candidates[0]
		default:
			resolution.Choices[capability] = candidates
		}
	}
	return resolution
}
