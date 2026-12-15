package delegation

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	Read  = "read"
	Write = "write"

	maxDefinitionSize = 64 << 10
	maxStages         = 10
)

// Origin informa de onde veio uma definição ou ligação.
type Origin string

const (
	OriginBuiltin   Origin = "builtin"
	OriginGlobal    Origin = "global"
	OriginWorkspace Origin = "workspace"
)

// Agent é um papel lógico (decisão 003). Não diz quem o executa.
type Agent struct {
	ID           string
	Description  string
	Instructions string
	Origin       Origin
	Path         string
}

// Pipeline é um fluxo com passos em sequência (decisão 002).
type Pipeline struct {
	ID          string   `json:"-"`
	Version     int      `json:"version"`
	Description string   `json:"description"`
	Stages      []Stage  `json:"stages"`
	Next        []string `json:"next"`
	Origin      Origin   `json:"-"`
	Path        string   `json:"-"`
}

type Stage struct {
	ID     string `json:"id"`
	Agent  string `json:"agent"`
	Access string `json:"access"`
	Goal   string `json:"goal"`
}

type Definitions struct {
	Agents           map[string]Agent
	Pipelines        map[string]Pipeline
	Pending          bool
	invalidAgents    map[string]Failure
	invalidPipelines map[string]Failure
}

// notNeutral são as chaves que ligariam o conhecimento portátil a um executor.
var notNeutral = map[string]bool{
	"runtime": true, "model": true, "vendor": true, "provider": true, "tools": true, "command": true,
}

//go:embed builtin
var builtinFiles embed.FS

// Builtin devolve os papéis e fluxos que acompanham o Cerne.
func Builtin() (Definitions, error) {
	definitions := Definitions{Agents: map[string]Agent{}, Pipelines: map[string]Pipeline{}}
	agents, err := builtinFiles.ReadDir("builtin/agents")
	if err != nil {
		return Definitions{}, err
	}
	for _, entry := range agents {
		file := path.Join("builtin/agents", entry.Name())
		data, err := builtinFiles.ReadFile(file)
		if err != nil {
			return Definitions{}, err
		}
		agent, err := ParseAgent(strings.TrimSuffix(entry.Name(), ".md"), file, data)
		if err != nil {
			return Definitions{}, err
		}
		agent.Origin = OriginBuiltin
		definitions.Agents[agent.ID] = agent
	}
	pipelines, err := builtinFiles.ReadDir("builtin/pipelines")
	if err != nil {
		return Definitions{}, err
	}
	for _, entry := range pipelines {
		file := path.Join("builtin/pipelines", entry.Name())
		data, err := builtinFiles.ReadFile(file)
		if err != nil {
			return Definitions{}, err
		}
		pipeline, err := ParsePipeline(strings.TrimSuffix(entry.Name(), ".json"), file, data)
		if err != nil {
			return Definitions{}, err
		}
		pipeline.Origin = OriginBuiltin
		definitions.Pipelines[pipeline.ID] = pipeline
	}
	return definitions, nil
}

// Pipeline devolve um fluxo cujas referências existem.
func (definitions Definitions) Pipeline(id string) (Pipeline, error) {
	if failure, ok := definitions.invalidPipelines[id]; ok {
		return Pipeline{}, failure
	}
	pipeline, ok := definitions.Pipelines[id]
	if !ok {
		return Pipeline{}, Failure{Code: "pipeline-not-found", Detail: id}
	}
	for _, stage := range pipeline.Stages {
		if failure, ok := definitions.invalidAgents[stage.Agent]; ok {
			return Pipeline{}, failure
		}
		if _, ok := definitions.Agents[stage.Agent]; !ok {
			return Pipeline{}, invalid(pipeline.Path, "unknown-agent", stage.Agent)
		}
	}
	for _, next := range pipeline.Next {
		if _, ok := definitions.Pipelines[next]; !ok {
			if _, invalid := definitions.invalidPipelines[next]; invalid {
				continue
			}
			return Pipeline{}, invalid(pipeline.Path, "unknown-pipeline", next)
		}
	}
	return pipeline, nil
}

func (definitions Definitions) Agent(id string) (Agent, error) {
	if failure, ok := definitions.invalidAgents[id]; ok {
		return Agent{}, failure
	}
	agent, ok := definitions.Agents[id]
	if !ok {
		return Agent{}, Failure{Code: "agent-not-found", Detail: id}
	}
	return agent, nil
}

func (definitions Definitions) AgentIDs() []string {
	ids := map[string]bool{}
	for id := range definitions.Agents {
		if validID(id) {
			ids[id] = true
		}
	}
	for id := range definitions.invalidAgents {
		if validID(id) {
			ids[id] = true
		}
	}
	return sortedKeys(ids)
}

func (definitions Definitions) PipelineIDs() []string {
	ids := map[string]bool{}
	for id := range definitions.Pipelines {
		if validID(id) {
			ids[id] = true
		}
	}
	for id := range definitions.invalidPipelines {
		if validID(id) {
			ids[id] = true
		}
	}
	return sortedKeys(ids)
}

// Invalid devolve as falhas das definições ilegíveis. Inclui as de nome inválido, que não têm id e por
// isso não aparecem em AgentIDs e PipelineIDs.
func (definitions Definitions) Invalid() []Failure {
	failures := make([]Failure, 0, len(definitions.invalidAgents)+len(definitions.invalidPipelines))
	for _, id := range sortedKeys(definitions.invalidPipelines) {
		failures = append(failures, definitions.invalidPipelines[id])
	}
	for _, id := range sortedKeys(definitions.invalidAgents) {
		failures = append(failures, definitions.invalidAgents[id])
	}
	return failures
}

func (pipeline Pipeline) Stage(id string) (Stage, error) {
	for _, stage := range pipeline.Stages {
		if stage.ID == id {
			return stage, nil
		}
	}
	return Stage{}, Failure{Code: "stage-not-found", Detail: id}
}

// ParseAgent lê um papel: frontmatter com chaves simples e instruções em Markdown.
func ParseAgent(id, file string, data []byte) (Agent, error) {
	text, err := definitionText(id, file, data)
	if err != nil {
		return Agent{}, err
	}
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return Agent{}, invalid(file, "syntax", "---")
	}
	header, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return Agent{}, invalid(file, "syntax", "---")
	}
	agent := Agent{ID: id, Path: file, Instructions: strings.TrimSpace(body)}
	seen := map[string]bool{}
	for _, line := range strings.Split(header, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || key != strings.TrimSpace(key) || seen[key] {
			return Agent{}, invalid(file, "syntax", line)
		}
		seen[key] = true
		switch {
		case notNeutral[strings.ToLower(key)]:
			return Agent{}, Failure{Code: "definition-not-neutral", Detail: key, Path: file}
		case key == "output":
			return Agent{}, invalid(file, "unsupported-field", key)
		case key != "description":
			return Agent{}, invalid(file, "unknown-field", key)
		}
		if agent.Description, ok = simpleValue(value); !ok || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return Agent{}, invalid(file, "invalid-value", key)
		}
		if agent.Description == "" {
			return Agent{}, invalid(file, "missing-field", key)
		}
		if !singleLine(agent.Description) {
			return Agent{}, invalid(file, "invalid-value", key)
		}
	}
	if agent.Description == "" {
		return Agent{}, invalid(file, "missing-field", "description")
	}
	// O corpo aparece no terminal: sequências de escape são recusadas.
	if strings.ContainsFunc(body, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return Agent{}, invalid(file, "invalid-value", "instructions")
	}
	if agent.Instructions == "" {
		return Agent{}, invalid(file, "missing-field", "instructions")
	}
	return agent, nil
}

// ParsePipeline lê um fluxo. As referências a papéis e outros fluxos são conferidas por
// Definitions.Pipeline, quando todas as definições são conhecidas.
func ParsePipeline(id, file string, data []byte) (Pipeline, error) {
	text, err := definitionText(id, file, data)
	if err != nil {
		return Pipeline{}, err
	}
	var raw any
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return Pipeline{}, Failure{Code: "definition-invalid", Reason: "syntax", Path: file, Err: err}
	}
	if key := findNotNeutral(raw); key != "" {
		return Pipeline{}, Failure{Code: "definition-not-neutral", Detail: key, Path: file}
	}
	var pipeline Pipeline
	if err := decodeStrict([]byte(text), &pipeline); err != nil {
		return Pipeline{}, Failure{Code: "definition-invalid", Reason: "syntax", Path: file, Err: err}
	}
	pipeline.ID, pipeline.Path = id, file
	if pipeline.Version != 1 {
		return Pipeline{}, invalid(file, "invalid-value", "version")
	}
	if strings.TrimSpace(pipeline.Description) == "" {
		return Pipeline{}, invalid(file, "missing-field", "description")
	}
	if !singleLine(pipeline.Description) {
		return Pipeline{}, invalid(file, "invalid-value", "description")
	}
	if len(pipeline.Stages) == 0 || len(pipeline.Stages) > maxStages {
		return Pipeline{}, invalid(file, "invalid-value", "stages")
	}
	seen := map[string]bool{}
	for index, stage := range pipeline.Stages {
		field := fmt.Sprintf("stages[%d].", index)
		switch {
		case !validID(stage.ID) || seen[stage.ID]:
			return Pipeline{}, invalid(file, "invalid-value", field+"id")
		case !validID(stage.Agent):
			return Pipeline{}, invalid(file, "invalid-value", field+"agent")
		case stage.Access != Read && stage.Access != Write:
			return Pipeline{}, invalid(file, "invalid-value", field+"access")
		case strings.TrimSpace(stage.Goal) == "":
			return Pipeline{}, invalid(file, "missing-field", field+"goal")
		case !singleLine(stage.Goal):
			return Pipeline{}, invalid(file, "invalid-value", field+"goal")
		}
		seen[stage.ID] = true
	}
	for _, next := range pipeline.Next {
		if !validID(next) {
			return Pipeline{}, invalid(file, "invalid-value", "next")
		}
	}
	return pipeline, nil
}

func definitionText(id, file string, data []byte) (string, error) {
	if !validID(id) {
		return "", invalid(file, "invalid-value", "id")
	}
	if len(data) > maxDefinitionSize || !utf8.Valid(data) {
		return "", invalid(file, "syntax", "")
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n"), nil
}

// simpleValue aceita um escalar de uma linha, com aspas opcionais. Outras formas de YAML são
// recusadas para não serem lidas com sentido diferente do pretendido.
func simpleValue(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
		return value, !strings.ContainsAny(value, "\\\"'")
	}
	return value, value == "" || !strings.ContainsRune("\"'[{|>&*!%@`#", rune(value[0]))
}

func findNotNeutral(value any) string {
	switch value := value.(type) {
	case map[string]any:
		for _, key := range sortedKeys(value) {
			if notNeutral[strings.ToLower(key)] {
				return key
			}
			if found := findNotNeutral(value[key]); found != "" {
				return found
			}
		}
	case []any:
		for _, item := range value {
			if found := findNotNeutral(item); found != "" {
				return found
			}
		}
	}
	return ""
}

func decodeStrict(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("extra JSON value")
	}
	return nil
}

func validID(id string) bool {
	if id == "" || len(id) > 64 || id[0] == '-' || id[len(id)-1] == '-' {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

func singleLine(value string) bool {
	if strings.TrimSpace(value) == "" {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func invalid(file, reason, detail string) error {
	return Failure{Code: "definition-invalid", Reason: reason, Detail: detail, Path: file}
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
