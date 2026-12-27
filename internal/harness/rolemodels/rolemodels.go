// Package rolemodels keeps which model and effort the person chose for each role (spec 045). It stays on the
// person's machine: the role file never names a model.
package rolemodels

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/filelock"
	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

// DefaultEffort sends no effort: the provider's own default applies.
const DefaultEffort = "default"

// Efforts are the values a binding takes.
var Efforts = []string{DefaultEffort, "low", "medium", "high"}

// Binding is the model, as SLUG or PROVIDER:SLUG, and the effort of a role.
type Binding struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

// String is the binding as the person reads it.
func (b Binding) String() string { return b.Model + " · " + b.Effort }

// NoModelError is a role that cannot run: the person chose no model for it, or the one they chose is unavailable.
type NoModelError struct{ Role, Reason string }

func (e *NoModelError) Error() string {
	text := "role " + e.Role + " has no model"
	if e.Reason != "" {
		text += ": " + e.Reason
	}
	return text
}

type file struct {
	SchemaVersion int                `json:"schema_version"`
	Roles         map[string]Binding `json:"roles"`
}

// Path is the bindings file of home.
func Path(home string) string { return filepath.Join(home, ".cerne", "agent", "role-models.json") }

// Load reads the bindings by role name. No file means none; a file it cannot read is an error, never an empty set,
// so Set does not write over it.
func Load(path string) (map[string]Binding, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]Binding{}, nil
	}
	if err != nil {
		return nil, err
	}
	var saved file
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	if saved.SchemaVersion != 1 {
		return nil, fmt.Errorf("%s has schema_version %d; this version of cerne reads 1", path, saved.SchemaVersion)
	}
	for role, binding := range saved.Roles {
		if binding.Model == "" || !slices.Contains(Efforts, binding.Effort) {
			return nil, fmt.Errorf("%s: role %s needs a model and an effort: default, low, medium or high", path, role)
		}
	}
	if saved.Roles == nil {
		saved.Roles = map[string]Binding{}
	}
	return saved.Roles, nil
}

// Set gives every role in names the same binding and keeps the others, also when two processes write at once.
func Set(path string, names []string, binding Binding) error {
	if binding.Model == "" || !slices.Contains(Efforts, binding.Effort) {
		return fmt.Errorf("invalid binding %q with effort %q", binding.Model, binding.Effort)
	}
	return update(path, func(bindings map[string]Binding) {
		for _, name := range names {
			bindings[name] = binding
		}
	})
}

// Unset leaves the roles in names without a model.
func Unset(path string, names []string) error {
	return update(path, func(bindings map[string]Binding) {
		for _, name := range names {
			delete(bindings, name)
		}
	})
}

func update(path string, change func(map[string]Binding)) error {
	dir := filepath.Dir(path)
	for _, dir := range []string{filepath.Dir(dir), dir} {
		if err := privatefile.EnsureDir(dir); err != nil {
			return err
		}
	}
	unlock, err := filelock.Lock(path+".lock", true, 5*time.Second)
	if err != nil {
		return err
	}
	defer unlock()
	bindings, err := Load(path)
	if err != nil {
		return err
	}
	change(bindings)
	data, err := json.MarshalIndent(file{SchemaVersion: 1, Roles: bindings}, "", "  ")
	if err != nil {
		return err
	}
	return privatefile.Write(path, append(data, '\n'))
}
