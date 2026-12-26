// Package teams reads agent teams (YAML, spec 037 contracts/team.md) and validates their deliveries.
package teams

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

const maxTeamSize = 64 << 10

// Step is one stage of a script team.
type Step struct {
	Role        string `yaml:"role" json:"role"`
	Instruction string `yaml:"instruction" json:"instruction"`
}

// Team is a validated team file.
type Team struct {
	Name         string   `yaml:"-" json:"name"`
	Origin       string   `yaml:"-" json:"origin"`
	Path         string   `yaml:"-" json:"path"`
	Description  string   `yaml:"description" json:"description"`
	Capabilities []string `yaml:"capabilities" json:"capabilities"`
	Coordination string   `yaml:"coordination" json:"coordination"`
	Leader       string   `yaml:"leader" json:"leader,omitempty"`
	Roles        []string `yaml:"roles" json:"roles,omitempty"`
	Steps        []Step   `yaml:"steps" json:"steps,omitempty"`
	Skills       []string `yaml:"skills" json:"skills,omitempty"`
}

// Members lists every role the team runs, leader first, without repeats.
func (t Team) Members() []string {
	var members []string
	add := func(name string) {
		for _, seen := range members {
			if seen == name {
				return
			}
		}
		members = append(members, name)
	}
	if t.Leader != "" {
		add(t.Leader)
	}
	for _, role := range t.Roles {
		add(role)
	}
	for _, step := range t.Steps {
		add(step.Role)
	}
	return members
}

// Error is a rejected team, with one of the codes of the team contract.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Code + ": " + e.Message }

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

func fail(code, format string, values ...any) (Team, error) {
	return Team{}, &Error{Code: code, Message: fmt.Sprintf(format, values...)}
}

// Parse validates one team file. roleExists says whether a role name can be found in any origin (FR-004).
func Parse(name string, data []byte, roleExists func(string) bool) (Team, error) {
	if !namePattern.MatchString(name) {
		return fail("team-name-invalid", "team name %q must use lowercase letters, digits and hyphens, up to 64 characters", name)
	}
	if len(data) > maxTeamSize {
		return fail("team-too-large", "team file is larger than 64 KiB")
	}
	var team Team
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&team); err != nil && !errors.Is(err, io.EOF) {
		if strings.Contains(err.Error(), "not found in type") {
			return fail("team-key-unknown", "%s", strings.TrimPrefix(err.Error(), "yaml: unmarshal errors:\n  "))
		}
		return fail("team-yaml-invalid", "%s", err.Error())
	}
	team.Name = name
	if strings.TrimSpace(team.Description) == "" {
		return fail("team-description-missing", "description is required")
	}
	if len([]rune(team.Description)) > 300 {
		return fail("team-yaml-invalid", "description is longer than 300 characters")
	}
	if len(team.Capabilities) == 0 {
		return fail("team-capabilities-invalid", "capabilities needs at least one name, such as implementation or review")
	}
	for _, capability := range team.Capabilities {
		if !namePattern.MatchString(capability) {
			return fail("team-capabilities-invalid", "capability %q must use lowercase letters, digits and hyphens", capability)
		}
	}
	for _, skill := range team.Skills {
		if !namePattern.MatchString(skill) {
			return fail("team-yaml-invalid", "skill %q must use lowercase letters, digits and hyphens", skill)
		}
	}
	switch team.Coordination {
	case "leader":
		if team.Leader == "" {
			return fail("team-leader-missing", "coordination leader needs leader: ROLE")
		}
		if len(team.Roles) == 0 {
			return fail("team-roles-invalid", "coordination leader needs at least one role in roles")
		}
		if len(team.Steps) > 0 {
			return fail("team-steps-invalid", "steps are only for coordination script")
		}
	case "single":
		if team.Leader != "" {
			return fail("team-key-unknown", "leader is only for coordination leader")
		}
		if len(team.Roles) != 1 {
			return fail("team-roles-invalid", "coordination single needs exactly one role in roles")
		}
		if len(team.Steps) > 0 {
			return fail("team-steps-invalid", "steps are only for coordination script")
		}
	case "script":
		if team.Leader != "" {
			return fail("team-key-unknown", "leader is only for coordination leader")
		}
		if len(team.Roles) > 0 {
			return fail("team-roles-invalid", "roles are not used by coordination script; name each step's role")
		}
		if len(team.Steps) == 0 {
			return fail("team-steps-invalid", "coordination script needs at least one step")
		}
		for i, step := range team.Steps {
			if step.Role == "" || strings.TrimSpace(step.Instruction) == "" {
				return fail("team-steps-invalid", "step %d needs role and instruction", i+1)
			}
			if len([]rune(step.Instruction)) > 2000 {
				return fail("team-steps-invalid", "step %d instruction is longer than 2000 characters", i+1)
			}
		}
	case "panel":
		// Members' access (read only) is checked when the panel runs, where roles are known (spec 039).
		if team.Leader != "" || len(team.Steps) > 0 || len(team.Roles) < 2 || len(team.Roles) > 5 {
			return fail("team-panel-invalid", "coordination panel needs 2 to 5 roles, without leader or steps")
		}
	default:
		return fail("team-coordination-invalid", "coordination must be leader, script, single or panel")
	}
	for _, role := range team.Members() {
		if roleExists == nil || !roleExists(role) {
			return fail("team-role-unknown", "role %q does not exist; run cerne agent roles", role)
		}
	}
	return team, nil
}
