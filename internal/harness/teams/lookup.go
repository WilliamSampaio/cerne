package teams

import (
	"embed"
	"errors"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/origin"
)

//go:embed builtin/*.yaml
var builtin embed.FS

// Invalid is a team file that was rejected, with the reason.
type Invalid struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Set is every team found, after precedence, and the files that were rejected.
type Set struct {
	Teams   []Team
	Invalid []Invalid
}

// Find returns the team with this name.
func (s Set) Find(name string) (Team, bool) {
	for _, team := range s.Teams {
		if team.Name == name {
			return team, true
		}
	}
	return Team{}, false
}

// Rejected returns the reason a team with this name was rejected, if it was.
func (s Set) Rejected(name string) (Invalid, bool) {
	for _, invalid := range s.Invalid {
		if strings.TrimSuffix(filepath.Base(invalid.Path), ".yaml") == name {
			return invalid, true
		}
	}
	return Invalid{}, false
}

// Load reads project teams (.cerne/teams under projectRoot), then user teams (userDir), then the built-in ones;
// the first origin with a name wins, without merging (FR-003).
func Load(projectRoot, userDir string, roleExists func(string) bool) Set {
	var set Set
	seen := map[string]bool{}
	add := func(team Team) {
		if !seen[team.Name] {
			seen[team.Name] = true
			set.Teams = append(set.Teams, team)
		}
	}
	for _, source := range []struct{ name, dir string }{{"project", filepath.Join(projectRoot, ".cerne", "teams")}, {"user", userDir}} {
		if source.dir == "" || projectRoot == "" && source.name == "project" {
			continue
		}
		for _, file := range origin.Files(source.dir, ".yaml", maxTeamSize) {
			team, err := Team{}, file.Err
			if err == nil {
				team, err = Parse(file.Name, file.Data, roleExists)
			}
			if err != nil {
				code, message := "team-yaml-invalid", err.Error()
				var teamErr *Error
				switch {
				case errors.As(err, &teamErr):
					code, message = teamErr.Code, teamErr.Message
				case errors.Is(err, origin.ErrOutside):
					code, message = "team-outside-origin", "team file points outside "+source.dir
				case errors.Is(err, origin.ErrTooLarge):
					code, message = "team-too-large", "team file is larger than 64 KiB"
				}
				set.Invalid = append(set.Invalid, Invalid{Path: file.Path, Code: code, Message: message})
				continue
			}
			team.Origin, team.Path = source.name, file.Path
			add(team)
		}
	}
	files, _ := fs.ReadDir(builtin, "builtin")
	for _, file := range files {
		data, _ := builtin.ReadFile("builtin/" + file.Name())
		team, err := Parse(strings.TrimSuffix(file.Name(), ".yaml"), data, func(string) bool { return true })
		if err != nil {
			panic("built-in team " + file.Name() + ": " + err.Error()) // caught by the package tests
		}
		team.Origin = "builtin"
		add(team)
	}
	sort.Slice(set.Teams, func(i, j int) bool { return set.Teams[i].Name < set.Teams[j].Name })
	return set
}
