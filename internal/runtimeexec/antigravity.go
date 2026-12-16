package runtimeexec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// antigravity foi verificado com agy 1.5.31 no Linux; Windows e macOS seguem a documentação.
var antigravity = adapter{
	models: &modelQuery{args: []string{"models"}, parse: parseAntigravityModels},
	prepare: func(request *Request) (func(), error) {
		event, err := json.Marshal(map[string]any{"event": "user", "message": map[string]string{"content": request.Task}})
		if err != nil {
			return nil, err
		}
		request.Task = string(event) + "\n"
		return func() {}, nil
	},
	arguments: func(request Request) []string {
		allow := []string{}
		for _, reference := range request.References {
			if !filepath.IsAbs(reference) || strings.ContainsRune(reference, '(') || strings.ContainsRune(reference, ')') || strings.IndexFunc(reference, unicode.IsControl) >= 0 {
				continue
			}
			allow = append(allow, "read_file("+reference+")")
		}
		deny := []string{"mcp(*)", "unsandboxed(*)"}
		settings := map[string]any{"permissions": map[string]any{"allow": allow}}
		if request.Write {
			for _, verb := range claudeDeniedGit {
				if verb != "-*" {
					deny = append(deny, "command(git "+verb+")")
				}
			}
			// git -C e outras opções antes do verbo só são detectadas pela verificação após o passo.
			settings["agentMode"] = "accept-edits"
			settings["toolPermission"] = "proceed-in-sandbox"
			settings["enableTerminalSandbox"] = true
		} else {
			settings["agentMode"] = ""
			settings["toolPermission"] = "request-review"
			deny = append(deny, "write_file(*)", "command(*)")
		}
		settings["permissions"].(map[string]any)["deny"] = deny
		data, _ := json.Marshal(settings)
		arguments := []string{"--input-format", "stream-json", "--output-format", "stream-json", "--disable-slash-commands", "--settings", string(data)}
		if request.Model != "" {
			arguments = append(arguments, "--model", request.Model)
		}
		if request.Effort != "" {
			arguments = append(arguments, "--effort", request.Effort)
		}
		return arguments
	},
	parse: func(output []byte) (string, error) {
		if len(output) == 0 {
			return "", ErrNoResult
		}
		var event struct {
			Result struct {
				Status        string `json:"status"`
				Response      string `json:"response"`
				Error         string `json:"error"`
				DeniedActions []struct {
					Action string `json:"action"`
				} `json:"denied_actions"`
			} `json:"result"`
		}
		if json.Unmarshal(output, &event) != nil {
			return "", ErrNoResult
		}
		response, detail := event.Result.Response, event.Result.Error
		if event.Result.Status == "SUCCESS" && detail == "" {
			if response == "" && len(event.Result.DeniedActions) > 0 {
				actions := []string{}
				for _, denied := range event.Result.DeniedActions {
					if denied.Action != "" && !slices.Contains(actions, denied.Action) {
						actions = append(actions, denied.Action)
					}
				}
				return "", fmt.Errorf("antigravity: action denied: %s", strings.Join(actions, ", "))
			}
			return response, nil
		}
		if response == "" {
			response = detail
		}
		diagnostic := fmt.Sprintf("antigravity status %s: %s", event.Result.Status, detail)
		if runes := []rune(diagnostic); len(runes) > maxDiagnostic {
			diagnostic = string(runes[:maxDiagnostic])
		}
		return response, errors.New(diagnostic)
	},
	usage: func(output []byte) *Usage {
		var event struct {
			Result struct {
				Usage json.RawMessage `json:"usage"`
			} `json:"result"`
		}
		if json.Unmarshal(output, &event) != nil {
			return nil
		}
		// agy 1.5.31 reports input_tokens separately from cache_read_tokens.
		var fields map[string]json.RawMessage
		if json.Unmarshal(event.Result.Usage, &fields) != nil {
			return nil
		}
		input, a := token(fields, "input_tokens")
		cached, b := token(fields, "cache_read_tokens")
		outputTokens, c := token(fields, "output_tokens")
		if !a || !b || !c {
			return nil
		}
		input, ok := add(input, cached)
		if !ok {
			return nil
		}
		return validUsage(input, cached, outputTokens)
	},
	readLimits:  []string{LimitReads},
	writeLimits: []string{LimitReads},
}

// resultLineBuffer guarda só o último evento result completo, com memória limitada por linha.
type resultLineBuffer struct {
	line   []byte
	data   []byte
	long   bool
	onLine func([]byte)
}

func (buffer *resultLineBuffer) Write(chunk []byte) (int, error) {
	for _, part := range bytes.SplitAfter(chunk, []byte{'\n'}) {
		if len(part) == 0 {
			continue
		}
		complete := part[len(part)-1] == '\n'
		if !buffer.long {
			if len(buffer.line)+len(part) > maxOutput {
				buffer.line, buffer.long = nil, true
			} else {
				buffer.line = append(buffer.line, part...)
			}
		}
		if complete {
			if !buffer.long {
				buffer.accept(buffer.line)
			}
			buffer.line, buffer.long = nil, false
		}
	}
	return len(chunk), nil
}

func (buffer *resultLineBuffer) accept(line []byte) {
	if buffer.onLine != nil {
		buffer.onLine(bytes.TrimSpace(line))
		return
	}
	var event struct {
		Event string `json:"event"`
	}
	if json.Unmarshal(bytes.TrimSpace(line), &event) == nil && event.Event == "result" {
		buffer.data = append(buffer.data[:0], bytes.TrimSpace(line)...)
	}
}

func (buffer *resultLineBuffer) finish() {
	if !buffer.long {
		buffer.accept(buffer.line)
	}
}
