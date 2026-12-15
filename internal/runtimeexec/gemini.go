package runtimeexec

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// geminiPrompt força o modo não interativo. O Gemini o acrescenta depois da tarefa, recebida por stdin.
const geminiPrompt = "Carry out the task above."

// gemini segue a documentação oficial; não foi validado com a ferramenta real. O modo plan não é usado:
// sem interação, ele passa sozinho para yolo quando o agente termina de planejar. --skip-trust também
// não, porque carregaria configurações, hooks e servidores de um repositório em que o usuário não confiou.
var gemini = adapter{
	prepare: func(request *Request) (func(), error) {
		if request.Effort != "" {
			return nil, ErrEffortUnsupported
		}
		return func() {}, nil
	},
	arguments: func(request Request) []string {
		mode := "default"
		if request.Write {
			mode = "auto_edit"
		}
		arguments := []string{"-p", geminiPrompt, "--output-format", "json", "--approval-mode", mode}
		if request.Model != "" {
			arguments = append(arguments, "-m", request.Model)
		}
		for _, directory := range geminiDirectories(request.References) {
			arguments = append(arguments, "--include-directories", directory)
		}
		return arguments
	},
	parse: func(output []byte) (string, error) {
		var response struct {
			Response string          `json:"response"`
			Error    json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(output, &response); err != nil {
			return "", ErrNoResult
		}
		if len(response.Error) == 0 || string(response.Error) == "null" {
			return response.Response, nil
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, response.Error); err != nil {
			return "", ErrNoResult
		}
		detail := compact.String()
		if runes := []rune(detail); len(runes) > maxDiagnostic {
			detail = string(runes[:maxDiagnostic])
		}
		// Sem resposta, o erro ocupa o resultado, para não se perder atrás da saída de erro do processo.
		if response.Response == "" {
			response.Response = detail
		}
		return response.Response, errors.New("gemini informou erro: " + detail)
	},
	// A documentação não diz o que ocorre, sem interação, com um comando que precisa de aprovação.
	readLimits:  []string{LimitReads, LimitShellWrites},
	writeLimits: []string{LimitReads, LimitShellWrites},
}

// geminiDirectories devolve os diretórios das referências; um arquivo só é alcançado pelo diretório
// dele. Um caminho com vírgula fica de fora, porque seria lido como dois outros diretórios.
func geminiDirectories(references []string) []string {
	var directories []string
	for _, path := range references {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			path = filepath.Dir(path)
		}
		if !strings.Contains(path, ",") && !slices.Contains(directories, path) {
			directories = append(directories, path)
		}
	}
	return directories
}
