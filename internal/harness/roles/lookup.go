package roles

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
	for _, origin := range []struct{ name, dir string }{{"project", filepath.Join(projectRoot, ".cerne", "roles")}, {"user", userDir}} {
		if origin.dir == "" || projectRoot == "" && origin.name == "project" {
			continue
		}
		entries, err := os.ReadDir(origin.dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			path := filepath.Join(origin.dir, entry.Name())
			role, err := readFile(origin.dir, path)
			if err != nil {
				code, message := "role-header-invalid", err.Error()
				if roleErr, ok := err.(*Error); ok {
					code, message = roleErr.Code, roleErr.Message
				}
				set.Invalid = append(set.Invalid, Invalid{Path: path, Code: code, Message: message})
				continue
			}
			role.Origin, role.Path = origin.name, path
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

func readFile(dir, path string) (Role, error) {
	name := strings.TrimSuffix(filepath.Base(path), ".md")
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return Role{}, err
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return Role{}, err
	}
	if rel, err := filepath.Rel(root, resolved); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return Role{}, &Error{Code: "role-outside-origin", Message: "role file points outside " + dir}
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return Role{}, err
	}
	if info.Size() > maxRoleSize {
		return Role{}, &Error{Code: "role-too-large", Message: "role file is larger than 64 KiB"}
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return Role{}, err
	}
	return Parse(name, data)
}
