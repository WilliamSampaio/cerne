// Package roles reads agent roles: Markdown files with a restricted YAML header (spec 036, contracts/role.md).
package roles

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxRoleSize = 64 << 10

// Role is a validated role file.
type Role struct {
	Name         string   `json:"name"`
	Origin       string   `json:"origin"`
	Path         string   `json:"path"`
	Description  string   `json:"description"`
	Access       string   `json:"access"`
	Model        string   `json:"model"`
	Skills       []string `json:"skills"`
	Web          bool     `json:"web,omitempty"` // may use web_fetch; only with access read (spec 039)
	Instructions string   `json:"-"`
}

// Error is a rejected role, with one of the codes of the role contract.
type Error struct {
	Code, Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

var (
	namePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	skillPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

func fail(code, format string, values ...any) (Role, error) {
	return Role{}, &Error{Code: code, Message: fmt.Sprintf(format, values...)}
}

// Parse validates one role file named name (the file name without .md).
func Parse(name string, data []byte) (Role, error) {
	if !namePattern.MatchString(name) {
		return fail("role-name-invalid", "role name %q must use lowercase letters, digits and hyphens, up to 64 characters", name)
	}
	if len(data) > maxRoleSize {
		return fail("role-too-large", "role file is %d bytes; the limit is %d", len(data), maxRoleSize)
	}
	if !utf8.Valid(data) {
		return fail("role-header-invalid", "role file is not UTF-8 text")
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return fail("role-header-missing", "role file must start with a --- header")
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return fail("role-header-missing", "role header has no closing ---")
	}
	values := map[string]any{}
	listKey := ""
	for i, line := range lines[1:end] {
		number := i + 2
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if item, ok := strings.CutPrefix(trimmed, "- "); ok && listKey != "" {
			values[listKey] = append(values[listKey].([]string), unquote(strings.TrimSpace(item)))
			continue
		}
		if line != strings.TrimLeft(line, " \t") {
			return fail("role-header-invalid", "line %d: unexpected indentation", number)
		}
		key, value, ok := strings.Cut(line, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" {
			return fail("role-header-invalid", "line %d: expected key: value", number)
		}
		if _, seen := values[key]; seen {
			return fail("role-header-invalid", "line %d: key %q appears twice", number, key)
		}
		switch key {
		case "description", "access", "model", "skills", "web":
		case "output":
			return fail("role-key-reserved", "key output is reserved for a later version")
		default:
			return fail("role-key-unknown", "unknown key %q", key)
		}
		listKey = ""
		switch {
		case value == "":
			values[key] = []string{}
			listKey = key
		case strings.HasPrefix(value, "["):
			if !strings.HasSuffix(value, "]") {
				return fail("role-header-invalid", "line %d: unclosed list", number)
			}
			list := []string{}
			for _, item := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(value, "["), "]"), ",") {
				if item = unquote(strings.TrimSpace(item)); item != "" {
					list = append(list, item)
				}
			}
			values[key] = list
		default:
			values[key] = unquote(value)
		}
	}
	role := Role{Name: name, Access: "read", Model: "default", Skills: []string{}}
	scalar := func(key string) (string, bool) {
		value, present := values[key]
		if !present {
			return "", true
		}
		text, ok := value.(string)
		return text, ok
	}
	description, ok := scalar("description")
	if !ok || description == "" {
		return fail("role-description-missing", "description is required, as one line of text")
	}
	if len([]rune(description)) > 300 {
		return fail("role-header-invalid", "description is longer than 300 characters")
	}
	role.Description = description
	if access, ok := scalar("access"); !ok || (access != "" && access != "read" && access != "run" && access != "write") {
		return fail("role-access-invalid", "access must be read, run or write")
	} else if access != "" {
		role.Access = access
	}
	if model, ok := scalar("model"); !ok || (model != "" && model != "small" && model != "default" && model != "large") {
		return fail("role-model-invalid", "model must be small, default or large")
	} else if model != "" {
		role.Model = model
	}
	if web, ok := scalar("web"); !ok || (web != "" && web != "true" && web != "false") {
		return fail("role-web-invalid", "web must be true or false")
	} else if role.Web = web == "true"; role.Web && role.Access != "read" {
		return fail("role-web-invalid", "web: true needs access: read")
	}
	if raw, present := values["skills"]; present {
		list, ok := raw.([]string)
		if !ok {
			return fail("role-skills-invalid", "skills must be a list of skill names")
		}
		for _, skill := range list {
			if !skillPattern.MatchString(skill) {
				return fail("role-skills-invalid", "skill name %q must use lowercase letters, digits and hyphens", skill)
			}
		}
		role.Skills = list
	}
	role.Instructions = strings.TrimSpace(strings.Join(lines[end+1:], "\n"))
	if role.Instructions == "" {
		return fail("role-body-empty", "role has no instructions after the header")
	}
	return role, nil
}

func unquote(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}
