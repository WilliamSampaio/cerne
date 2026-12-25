package roles

import (
	"embed"
	"errors"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/origin"
)

//go:embed builtin/*.md
var builtin embed.FS

// Invalid is a role file that was rejected, with the reason.
type Invalid struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Set is every role found, after precedence, and the files that were rejected.
type Set struct {
	Roles   []Role
	Invalid []Invalid
}

// Find returns the role with this name.
func (s Set) Find(name string) (Role, bool) {
	for _, role := range s.Roles {
		if role.Name == name {
			return role, true
		}
	}
	return Role{}, false
}

// Load reads project roles (.cerne/roles under projectRoot), then user roles (userDir), then the built-in ones.
// The first origin with a name wins; roles are never merged (FR-003).
func Load(projectRoot, userDir string) Set {
	var set Set
	seen := map[string]bool{}
	add := func(role Role) {
		if !seen[role.Name] {
			seen[role.Name] = true
			set.Roles = append(set.Roles, role)
		}
	}
	for _, source := range []struct{ name, dir string }{{"project", filepath.Join(projectRoot, ".cerne", "roles")}, {"user", userDir}} {
		if source.dir == "" || projectRoot == "" && source.name == "project" {
			continue
		}
		for _, file := range origin.Files(source.dir, ".md", maxRoleSize) {
			role, err := Role{}, file.Err
			if err == nil {
				role, err = Parse(file.Name, file.Data)
			}
			if err != nil {
				code, message := "role-header-invalid", err.Error()
				var roleErr *Error
				switch {
				case errors.As(err, &roleErr):
					code, message = roleErr.Code, roleErr.Message
				case errors.Is(err, origin.ErrOutside):
					code, message = "role-outside-origin", "role file points outside "+source.dir
				case errors.Is(err, origin.ErrTooLarge):
					code, message = "role-too-large", "role file is larger than 64 KiB"
				}
				set.Invalid = append(set.Invalid, Invalid{Path: file.Path, Code: code, Message: message})
				continue
			}
			role.Origin, role.Path = source.name, file.Path
			add(role)
		}
	}
	files, _ := fs.ReadDir(builtin, "builtin")
	for _, file := range files {
		data, _ := builtin.ReadFile("builtin/" + file.Name())
		role, err := Parse(strings.TrimSuffix(file.Name(), ".md"), data)
		if err != nil {
			panic("built-in role " + file.Name() + ": " + err.Error()) // caught by the package tests
		}
		role.Origin = "builtin"
		add(role)
	}
	sort.Slice(set.Roles, func(i, j int) bool { return set.Roles[i].Name < set.Roles[j].Name })
	return set
}
