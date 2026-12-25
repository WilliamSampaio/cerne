package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"time"
)

type Registry struct {
	Root   string
	Policy Policy
}

func (r Registry) Definitions() []conn.Tool {
	return []conn.Tool{{Name: "read_file", Description: "Read a text file inside the working directory", Schema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"offset":{"type":"integer"},"limit":{"type":"integer"}},"required":["path"]}`)}, {Name: "list_files", Description: "List files inside the working directory", Schema: json.RawMessage(`{"type":"object","properties":{"glob":{"type":"string"}},"required":["glob"]}`)}, {Name: "search", Description: "Search text with a regular expression", Schema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"glob":{"type":"string"}},"required":["query"]}`)}, {Name: "edit_file", Description: "Replace one exact text occurrence in a file", Schema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"old":{"type":"string"},"new":{"type":"string"},"hash":{"type":"string"}},"required":["path","old","new","hash"]}`)}, {Name: "shell", Description: "Run a shell command in the working directory", Schema: json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"},"timeout_seconds":{"type":"integer"}},"required":["command"]}`)}}
}
func (r Registry) Execute(name string, args []byte) (string, error) {
	var input map[string]any
	if err := json.Unmarshal(args, &input); err != nil {
		return "", err
	}
	decision := r.Policy.Decision(name, false)
	if decision.Decision == "refused" {
		return "", fmt.Errorf("tool approval refused")
	}
	switch name {
	case "read_file":
		return ReadFile(r.Root, stringValue(input, "path"), intValue(input, "offset"), intValue(input, "limit"))
	case "list_files":
		value, err := ListFiles(r.Root, stringValue(input, "glob"))
		return stringJSON(value, err)
	case "search":
		value, err := Search(r.Root, stringValue(input, "query"), stringValue(input, "glob"))
		return stringJSON(value, err)
	case "edit_file":
		return "", EditFile(r.Root, stringValue(input, "path"), stringValue(input, "old"), stringValue(input, "new"), stringValue(input, "hash"))
	case "shell":
		timeout := time.Duration(intValue(input, "timeout_seconds")) * time.Second
		out, err := RunShell(context.Background(), r.Root, stringValue(input, "command"), timeout)
		return out, err
	}
	return "", fmt.Errorf("unknown tool %s", name)
}
func stringValue(input map[string]any, key string) string {
	value, _ := input[key].(string)
	return value
}
func intValue(input map[string]any, key string) int {
	value, _ := input[key].(float64)
	return int(value)
}
func stringJSON(value any, err error) (string, error) {
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(value)
	return string(data), err
}
