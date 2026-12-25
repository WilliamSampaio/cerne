package flows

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

// Invalid is a flow file that was rejected, with the reason.
type Invalid struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Set is every flow found, after precedence, and the files that were rejected.
type Set struct {
	Flows   []Flow
	Invalid []Invalid
}

// Find returns the flow with this name.
func (s Set) Find(name string) (Flow, bool) {
	for _, flow := range s.Flows {
		if flow.Name == name {
			return flow, true
		}
	}
	return Flow{}, false
}

// Rejected returns the reason a flow with this name was rejected, if it was.
func (s Set) Rejected(name string) (Invalid, bool) {
	for _, invalid := range s.Invalid {
		if strings.TrimSuffix(filepath.Base(invalid.Path), ".yaml") == name {
			return invalid, true
		}
	}
	return Invalid{}, false
}

// Load reads project flows (.cerne/flows under projectRoot), then user flows (userDir), then the built-in ones; the
// first origin with a name wins, without merging (FR-003).
func Load(projectRoot, userDir string) Set {
	var set Set
	seen := map[string]bool{}
	add := func(flow Flow) {
		if !seen[flow.Name] {
			seen[flow.Name] = true
			set.Flows = append(set.Flows, flow)
		}
	}
	for _, source := range []struct{ name, dir string }{{"project", filepath.Join(projectRoot, ".cerne", "flows")}, {"user", userDir}} {
		if source.dir == "" || projectRoot == "" && source.name == "project" {
			continue
		}
		for _, file := range origin.Files(source.dir, ".yaml", maxFlowSize) {
			flow, err := Flow{}, file.Err
			if err == nil {
				flow, err = Parse(file.Name, file.Data)
			}
			if err != nil {
				code, message := "flow-yaml-invalid", err.Error()
				var flowErr *Error
				switch {
				case errors.As(err, &flowErr):
					code, message = flowErr.Code, flowErr.Message
				case errors.Is(err, origin.ErrOutside):
					code, message = "flow-outside-origin", "flow file points outside "+source.dir
				case errors.Is(err, origin.ErrTooLarge):
					code, message = "flow-too-large", "flow file is larger than 64 KiB"
				}
				set.Invalid = append(set.Invalid, Invalid{Path: file.Path, Code: code, Message: message})
				continue
			}
			flow.Origin, flow.Path = source.name, file.Path
			add(flow)
		}
	}
	files, _ := fs.ReadDir(builtin, "builtin")
	for _, file := range files {
		data, _ := builtin.ReadFile("builtin/" + file.Name())
		flow, err := Parse(strings.TrimSuffix(file.Name(), ".yaml"), data)
		if err != nil {
			panic("built-in flow " + file.Name() + ": " + err.Error()) // caught by the package tests
		}
		flow.Origin = "builtin"
		add(flow)
	}
	sort.Slice(set.Flows, func(i, j int) bool { return set.Flows[i].Name < set.Flows[j].Name })
	return set
}
