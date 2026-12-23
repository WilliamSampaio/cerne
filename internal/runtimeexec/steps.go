package runtimeexec

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"unicode"
)

// Step é uma chamada de ferramenta do agente, sem conteúdo: a ferramenta, o arquivo ou padrão que ela
// tocou e o tamanho da resposta. Comandos de shell ficam de fora, porque podem levar segredos.
type Step struct {
	Tool        string `json:"tool"`
	Target      string `json:"target,omitempty"`
	ResultBytes int    `json:"result_bytes,omitempty"`
}

// maxSteps limita o registro de um agente que entra em laço.
const maxSteps = 200

// claudeEventReader lê a saída stream-json do Claude: os passos e os eventos finais. Uma linha sem
// tipo é a saída json de uma versão sem stream e conta como evento final.
type claudeEventReader struct {
	repository string
	finals     [][]byte
	steps      []Step
	pending    map[string]int
}

func (reader *claudeEventReader) accept(line []byte) {
	var event struct {
		Type    string `json:"type"`
		Message struct {
			Content []struct {
				Type      string          `json:"type"`
				ID        string          `json:"id"`
				Name      string          `json:"name"`
				Input     json.RawMessage `json:"input"`
				ToolUseID string          `json:"tool_use_id"`
				Content   json.RawMessage `json:"content"`
			} `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &event) != nil {
		return
	}
	switch event.Type {
	case "assistant":
		for _, content := range event.Message.Content {
			if content.Type != "tool_use" || len(reader.steps) >= maxSteps {
				continue
			}
			if reader.pending == nil {
				reader.pending = map[string]int{}
			}
			reader.pending[content.ID] = len(reader.steps)
			reader.steps = append(reader.steps, Step{Tool: printableStep(content.Name), Target: stepTarget(content.Name, content.Input, reader.repository)})
		}
	case "user":
		for _, content := range event.Message.Content {
			if index, ok := reader.pending[content.ToolUseID]; ok && content.Type == "tool_result" {
				reader.steps[index].ResultBytes = resultSize(content.Content)
			}
		}
	case "result", "":
		reader.finals = append(reader.finals, append([]byte(nil), line...))
	}
}

// final é o último evento final, que tem a resposta.
func (reader *claudeEventReader) final() []byte {
	if len(reader.finals) == 0 {
		return nil
	}
	return reader.finals[len(reader.finals)-1]
}

// usage cobre todos os turnos: uma tarefa em segundo plano encerra um turno e abre outro. O
// modelUsage de cada evento final já acumula a sessão inteira; o usage cobre só o seu turno e por isso
// é somado quando o modelUsage falta.
func (reader *claudeEventReader) usage() *Usage {
	final := reader.final()
	var cumulative struct {
		ModelUsage map[string]json.RawMessage `json:"modelUsage"`
	}
	if final != nil && json.Unmarshal(final, &cumulative) == nil && len(cumulative.ModelUsage) > 0 {
		return claudeUsage(final)
	}
	var total *Usage
	for index, final := range reader.finals {
		next := claudeUsage(final)
		if index == 0 {
			total = next
		} else {
			total = sumUsage(total, next)
		}
		if total == nil {
			return nil
		}
	}
	return total
}

// stepTarget devolve o arquivo, a pasta ou o glob de uma ferramenta de arquivos, relativo ao
// repositório quando está dentro dele. O padrão de uma busca fica de fora: pode ser um segredo que o
// agente procurou.
func stepTarget(tool string, input json.RawMessage, repository string) string {
	var keys []string
	switch tool {
	case "Read", "Edit", "Write":
		keys = []string{"file_path"}
	case "NotebookEdit":
		keys = []string{"notebook_path"}
	case "Glob":
		keys = []string{"pattern"}
	case "Grep":
		keys = []string{"path"}
	default:
		return ""
	}
	var fields map[string]any
	if json.Unmarshal(input, &fields) != nil {
		return ""
	}
	for _, key := range keys {
		value, ok := fields[key].(string)
		if !ok || value == "" {
			continue
		}
		if filepath.IsAbs(value) {
			if relative, err := filepath.Rel(repository, value); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				value = filepath.ToSlash(relative)
			}
		}
		return printableStep(value)
	}
	return ""
}

// resultSize é o tamanho do texto de uma resposta de ferramenta, que vem como texto ou como blocos.
func resultSize(content json.RawMessage) int {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return len(text)
	}
	var blocks []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &blocks) == nil {
		size := 0
		for _, block := range blocks {
			size += len(block.Text)
		}
		return size
	}
	return len(content)
}

func printableStep(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
	if runes := []rune(value); len(runes) > 200 {
		value = string(runes[:200])
	}
	return value
}
