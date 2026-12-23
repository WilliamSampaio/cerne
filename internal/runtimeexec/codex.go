package runtimeexec

import (
	"encoding/json"
	"errors"
)

// codex usa o sandbox do próprio Codex, que limita gravações mas não leituras. Ao escrever, as regras
// de comando do usuário são ignoradas, porque as que liberam um comando o executam fora do sandbox.
var codex = adapter{
	models: &modelQuery{args: []string{"debug", "models"}, parse: parseCodexModels},
	arguments: func(request Request) []string {
		arguments := []string{"exec", "--json", "--ephemeral", "--color", "never", "-C", request.Repository}
		if request.Write {
			arguments = append(arguments, "-s", "workspace-write", "--ignore-rules")
		} else {
			arguments = append(arguments, "-s", "read-only")
		}
		if request.Model != "" {
			arguments = append(arguments, "-m", request.Model)
		}
		if request.Effort != "" {
			// Prevalece sobre o nível do config.toml do usuário.
			arguments = append(arguments, "-c", "model_reasoning_effort="+request.Effort)
		}
		return append(arguments, "-")
	},
	readLimits:  []string{LimitReads},
	writeLimits: []string{LimitReads},
}

type codexEventReader struct {
	answer       string
	usage        *Usage
	invalidUsage bool
	diagnostic   string
	lastError    string
	failed       error
	steps        []Step
}

func (reader *codexEventReader) accept(line []byte) {
	var event struct {
		Type string `json:"type"`
		Item struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"item"`
		Usage   json.RawMessage `json:"usage"`
		Message string          `json:"message"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(line, &event) != nil {
		return
	}
	switch event.Type {
	case "item.completed":
		if event.Item.Type == "agent_message" {
			reader.answer = event.Item.Text
		} else if event.Item.Type != "reasoning" && event.Item.Type != "" && len(reader.steps) < maxSteps {
			reader.steps = append(reader.steps, Step{Tool: printableStep(event.Item.Type)})
		}
	case "turn.completed":
		next := usageFields(event.Usage, "input_tokens", "cached_input_tokens", "output_tokens")
		if next == nil {
			reader.invalidUsage = true
			reader.usage = nil
			return
		}
		if reader.usage == nil {
			reader.usage = next
		} else {
			reader.usage = sumUsage(reader.usage, next)
		}
		if reader.usage == nil {
			reader.invalidUsage = true
		}
	case "error":
		reader.diagnostic = appendDiagnostic(reader.diagnostic, event.Message)
		reader.lastError = event.Message
	case "turn.failed":
		if event.Error.Message != reader.lastError {
			reader.diagnostic = appendDiagnostic(reader.diagnostic, event.Error.Message)
		}
		reader.failed = errors.New("codex informou erro")
	}
	if reader.invalidUsage {
		reader.usage = nil
	}
}
