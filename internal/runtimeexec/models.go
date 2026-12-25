package runtimeexec

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/WilliamSampaio/cerne-cli/internal/proctree"
	"os"
	"strings"
	"unicode"
)

var (
	ErrModelsUnsupported = errors.New("runtime does not list models")
	ErrModelsFailed      = errors.New("runtime could not list models")
)

type Model struct {
	Name, DisplayName, Version string
	Default                    bool
}

type modelQuery struct {
	args  []string
	input string
	parse func([]byte) ([]Model, error)
}

// Models asks the runtime for its models without sending a model prompt or workspace content.
func Models(ctx context.Context, name string, declared []string) ([]Model, error) {
	adapter, executable := find(name, declared)
	path, err := locate(executable)
	if err != nil {
		return nil, err
	}
	if adapter.models == nil {
		return nil, ErrModelsUnsupported
	}
	dir, err := os.MkdirTemp("", "cerne-models-")
	if err != nil {
		return nil, ErrModelsFailed
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, modelTimeout)
	defer cancel()
	stdout := &limitedBuffer{limit: maxOutput}
	stderr := &tailBuffer{limit: maxDiagnostic}
	command := externalCommand(ctx, path, adapter.models.args, dir, adapter.models.input, stdout, stderr)
	err = proctree.Run(command)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || stdout.overflow {
		return nil, ErrModelsFailed
	}
	models, err := adapter.models.parse(stdout.data)
	if err != nil || len(models) == 0 {
		return nil, ErrModelsFailed
	}
	return models, nil
}

func cleanModel(name, display, version string, isDefault bool) (Model, bool) {
	clean := func(value string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, strings.ToValidUTF8(value, ""))
	}
	n := clean(name)
	if n != name || n == "" || strings.HasPrefix(n, "-") {
		return Model{}, false
	}
	return Model{Name: n, DisplayName: clean(display), Version: clean(version), Default: isDefault}, true
}

func parseCodexModels(data []byte) ([]Model, error) {
	var response struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Visibility  string `json:"visibility"`
		} `json:"models"`
	}
	if json.Unmarshal(data, &response) != nil {
		return nil, ErrModelsFailed
	}
	var models []Model
	for _, item := range response.Models {
		if item.Visibility == "hide" {
			continue
		}
		if model, ok := cleanModel(item.Slug, item.DisplayName, "", false); ok {
			models = append(models, model)
		}
	}
	return models, nil
}

func parseClaudeModels(data []byte) ([]Model, error) {
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		var response struct {
			Type     string `json:"type"`
			Response struct {
				Subtype   string `json:"subtype"`
				RequestID string `json:"request_id"`
				Response  struct {
					Models []struct {
						Value         string `json:"value"`
						ResolvedModel string `json:"resolvedModel"`
						DisplayName   string `json:"displayName"`
					} `json:"models"`
				} `json:"response"`
			} `json:"response"`
		}
		if json.Unmarshal(line, &response) != nil || response.Type != "control_response" || response.Response.RequestID != "1" {
			continue
		}
		if response.Response.Subtype != "success" {
			return nil, ErrModelsFailed
		}
		var models []Model
		for _, item := range response.Response.Response.Models {
			version := ""
			if item.ResolvedModel != item.Value {
				version = item.ResolvedModel
			}
			if model, ok := cleanModel(item.Value, item.DisplayName, version, item.Value == "default"); ok {
				models = append(models, model)
			}
		}
		return models, nil
	}
	return nil, ErrModelsFailed
}

func parseAntigravityModels(data []byte) ([]Model, error) {
	var models []Model
	for _, line := range bytes.Split(bytes.TrimSuffix(data, []byte{'\n'}), []byte{'\n'}) {
		line = bytes.TrimSuffix(line, []byte{'\r'})
		name, display, ok := bytes.Cut(line, []byte{'\t'})
		if !ok {
			return nil, ErrModelsFailed
		}
		if model, valid := cleanModel(string(name), string(display), "", false); valid {
			models = append(models, model)
		}
	}
	return models, nil
}
