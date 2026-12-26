// Package flows reads agent flows (YAML, spec 038 contracts/flow.md): steps that each need a capability, run in
// dependency order, and may send work back to an earlier step.
package flows

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

const maxFlowSize = 64 << 10

// Step is one stage of a flow. ID is its key in the file.
type Step struct {
	ID          string   `yaml:"-" json:"id"`
	Requires    string   `yaml:"requires" json:"requires"`
	DependsOn   []string `yaml:"depends_on,omitempty" json:"depends_on,omitempty"`
	ReturnsTo   string   `yaml:"returns_to,omitempty" json:"returns_to,omitempty"`
	MaxReturns  int      `yaml:"max_returns,omitempty" json:"max_returns,omitempty"`
	Deliverable string   `yaml:"deliverable" json:"deliverable"`
	Approval    string   `yaml:"approval,omitempty" json:"approval,omitempty"`
}

// Limits are the flow's own ceilings; Budget 0 means no budget.
type Limits struct {
	Returns int `json:"returns"`
	Budget  int `json:"budget"`
}

// Flow is a validated flow file. Steps keep the file's order, which breaks ties in the write queue.
type Flow struct {
	Name        string `json:"name"`
	Origin      string `json:"origin"`
	Path        string `json:"path,omitempty"`
	Version     string `json:"version"`
	Description string `json:"description"`
	WhenToUse   string `json:"when_to_use"`
	Limits      Limits `json:"limits"`
	Steps       []Step `json:"steps"`
}

// Step returns the step with this id.
func (f Flow) Step(id string) (Step, bool) {
	for _, step := range f.Steps {
		if step.ID == id {
			return step, true
		}
	}
	return Step{}, false
}

// Dependents lists the steps that depend directly on id.
func (f Flow) Dependents(id string) []string {
	var out []string
	for _, step := range f.Steps {
		for _, dependency := range step.DependsOn {
			if dependency == id {
				out = append(out, step.ID)
			}
		}
	}
	return out
}

// Error is a rejected flow, with one of the codes of the flow contract.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Code + ": " + e.Message }

var (
	namePattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
)

func fail(code, format string, values ...any) (Flow, error) {
	return Flow{}, &Error{Code: code, Message: fmt.Sprintf(format, values...)}
}

type rawFlow struct {
	Name        string `yaml:"name"`
	Version     string `yaml:"version"`
	Description string `yaml:"description"`
	WhenToUse   string `yaml:"when_to_use"`
	Limits      struct {
		Returns *int `yaml:"returns"`
		Budget  int  `yaml:"budget"`
	} `yaml:"limits"`
	Steps map[string]Step `yaml:"steps"`
}

// Parse validates one flow file named name (the file name without .yaml).
func Parse(name string, data []byte) (Flow, error) {
	if len(data) > maxFlowSize {
		return fail("flow-too-large", "flow file is larger than 64 KiB")
	}
	var raw rawFlow
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
		if strings.Contains(err.Error(), "not found in type") {
			return fail("flow-key-unknown", "%s", strings.TrimPrefix(err.Error(), "yaml: unmarshal errors:\n  "))
		}
		return fail("flow-yaml-invalid", "%v", err)
	}
	if raw.Name != name {
		return fail("flow-name-mismatch", "name %q must match the file name %q", raw.Name, name)
	}
	if !namePattern.MatchString(name) {
		return fail("flow-name-mismatch", "flow name %q must use lowercase letters, digits and hyphens, up to 64 characters", name)
	}
	if !versionPattern.MatchString(raw.Version) {
		return fail("flow-version-invalid", "version %q must look like 1.0.0", raw.Version)
	}
	for _, field := range []struct {
		key, value string
		max        int
	}{{"description", raw.Description, 300}, {"when_to_use", raw.WhenToUse, 500}} {
		if strings.TrimSpace(field.value) == "" {
			return fail("flow-field-missing", "%s is required", field.key)
		}
		if len([]rune(field.value)) > field.max {
			return fail("flow-yaml-invalid", "%s is longer than %d characters", field.key, field.max)
		}
	}
	flow := Flow{Name: name, Version: raw.Version, Description: raw.Description, WhenToUse: raw.WhenToUse, Limits: Limits{Returns: 3, Budget: raw.Limits.Budget}}
	if raw.Limits.Returns != nil {
		flow.Limits.Returns = *raw.Limits.Returns
	}
	if flow.Limits.Returns < 0 || flow.Limits.Returns > 20 {
		return fail("flow-yaml-invalid", "limits.returns must be from 0 to 20")
	}
	if flow.Limits.Budget < 0 {
		return fail("flow-yaml-invalid", "limits.budget must be a positive number of tokens")
	}
	order, err := stepOrder(data)
	if err != nil {
		return fail("flow-yaml-invalid", "%v", err)
	}
	if len(order) == 0 || len(order) > 30 {
		return fail("flow-field-missing", "a flow needs from 1 to 30 steps")
	}
	for _, id := range order {
		step := raw.Steps[id]
		step.ID = id
		if !namePattern.MatchString(id) {
			return fail("flow-yaml-invalid", "step id %q must use lowercase letters, digits and hyphens", id)
		}
		if step.Requires == "" {
			return fail("flow-field-missing", "step %s needs requires", id)
		}
		if !namePattern.MatchString(step.Requires) {
			return fail("flow-capability-invalid", "step %s requires %q, which is not a valid capability name", id, step.Requires)
		}
		if strings.TrimSpace(step.Deliverable) == "" {
			return fail("flow-field-missing", "step %s needs a deliverable", id)
		}
		if len([]rune(step.Deliverable)) > 1000 {
			return fail("flow-yaml-invalid", "step %s: deliverable is longer than 1000 characters", id)
		}
		if step.Approval != "" && step.Approval != "user" {
			return fail("flow-approval-invalid", "step %s: approval can only be user", id)
		}
		for _, dependency := range step.DependsOn {
			if _, ok := raw.Steps[dependency]; !ok {
				return fail("flow-step-unknown", "step %s depends on %s, which is not a step", id, dependency)
			}
		}
		flow.Steps = append(flow.Steps, step)
	}
	if cycle := findCycle(flow); cycle != "" {
		return fail("flow-cycle", "steps depend on each other in a cycle through %s", cycle)
	}
	for i, step := range flow.Steps {
		if step.ReturnsTo == "" {
			if step.MaxReturns != 0 {
				return fail("flow-max-returns-invalid", "step %s: max_returns needs returns_to", step.ID)
			}
			continue
		}
		if !flow.ancestor(step.ReturnsTo, step.ID) {
			return fail("flow-returns-to-invalid", "step %s returns to %s, which it does not depend on", step.ID, step.ReturnsTo)
		}
		if step.MaxReturns < 0 || step.MaxReturns > flow.Limits.Returns {
			return fail("flow-max-returns-invalid", "step %s: max_returns must be from 0 to limits.returns (%d)", step.ID, flow.Limits.Returns)
		}
		if step.MaxReturns == 0 {
			flow.Steps[i].MaxReturns = flow.Limits.Returns
		}
	}
	return flow, nil
}

// stepOrder reads the step ids in file order, which the decoded map loses.
func stepOrder(data []byte) ([]string, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil, err
	}
	if len(document.Content) == 0 {
		return nil, nil
	}
	root := document.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != "steps" {
			continue
		}
		steps := root.Content[i+1]
		if steps.Kind != yaml.MappingNode {
			return nil, errors.New("steps must be a map of step id to step")
		}
		var order []string
		for j := 0; j+1 < len(steps.Content); j += 2 {
			order = append(order, steps.Content[j].Value)
		}
		return order, nil
	}
	return nil, nil
}

// findCycle returns a step on a dependency cycle, or "".
func findCycle(flow Flow) string {
	state := map[string]int{} // 1 visiting, 2 done
	var visit func(id string) string
	visit = func(id string) string {
		switch state[id] {
		case 1:
			return id
		case 2:
			return ""
		}
		state[id] = 1
		step, _ := flow.Step(id)
		for _, dependency := range step.DependsOn {
			if found := visit(dependency); found != "" {
				return found
			}
		}
		state[id] = 2
		return ""
	}
	for _, step := range flow.Steps {
		if found := visit(step.ID); found != "" {
			return found
		}
	}
	return ""
}

// ancestor says whether a is reached from b by following depends_on.
func (f Flow) ancestor(a, b string) bool {
	step, _ := f.Step(b)
	for _, dependency := range step.DependsOn {
		if dependency == a || f.ancestor(a, dependency) {
			return true
		}
	}
	return false
}

// Between lists the steps that depend on from and that to depends on: the work a return to from must redo.
func (f Flow) Between(from, to string) []string {
	var out []string
	for _, step := range f.Steps {
		if step.ID != from && step.ID != to && f.ancestor(from, step.ID) && f.ancestor(step.ID, to) {
			out = append(out, step.ID)
		}
	}
	return out
}

// Encode writes a flow back as a flow file, steps in order; Parse of the result validates it again.
func Encode(f Flow) ([]byte, error) {
	steps := &yaml.Node{Kind: yaml.MappingNode}
	for _, step := range f.Steps {
		var value yaml.Node
		if err := value.Encode(step); err != nil {
			return nil, err
		}
		steps.Content = append(steps.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: step.ID}, &value)
	}
	head := map[string]any{"name": f.Name, "version": f.Version, "description": f.Description, "when_to_use": f.WhenToUse}
	document := &yaml.Node{Kind: yaml.MappingNode}
	for _, key := range []string{"name", "version", "description", "when_to_use"} {
		document.Content = append(document.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, &yaml.Node{Kind: yaml.ScalarNode, Value: head[key].(string)})
	}
	var limits yaml.Node
	if err := limits.Encode(map[string]int{"returns": f.Limits.Returns, "budget": f.Limits.Budget}); err != nil {
		return nil, err
	}
	document.Content = append(document.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "limits"}, &limits, &yaml.Node{Kind: yaml.ScalarNode, Value: "steps"}, steps)
	return yaml.Marshal(document)
}
