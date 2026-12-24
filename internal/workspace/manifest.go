package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// errManifestOutdated identifica os formatos 1 e 2. Não há conversão: os comandos mostram o formato 3.
var errManifestOutdated = errors.New("manifesto em formato anterior")

const (
	manifestVersion            = 3
	manifestOutdatedCause      = "manifesto em formato anterior"
	manifestOutdatedCorrection = `reescreva knowledge/cerne.json no formato 3: {"name": "<projeto>", "version": 3, "repositories": [{"name": "<pasta>", "origin": "<url>"}]}`
	manifestVersionCorrection  = "use uma versão do Cerne compatível com o manifesto"
)

// manifestFieldError recusa um campo do manifesto e diz qual. Field vai para o Path das falhas, para
// que as mensagens localizadas nomeiem o campo sem traduzir o valor.
type manifestFieldError struct {
	Code  string
	Field string
}

func (err manifestFieldError) Error() string { return err.Code + ": " + err.Field }

type manifest struct {
	Name             string
	Repositories     []RepositoryEntry
	VersionErr       error
	WorkflowDeclared bool
	WorkflowProvider string
	WorkflowErr      error
}

var (
	manifestFields   = map[string]bool{"name": true, "version": true, "repositories": true, "workflow": true}
	repositoryFields = map[string]bool{"name": true, "origin": true, "path": true}
)

func readManifest(path string) (manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return manifest{}, err
	}
	return parseManifest(data)
}

func parseManifest(data []byte) (manifest, error) {
	raw, err := decodeManifestObject(data)
	if err != nil {
		return manifest{}, err
	}
	var out manifest
	switch version := strings.TrimSpace(string(raw["version"])); version {
	case "", "1", "2":
		return manifest{}, errManifestOutdated
	case "3":
	default:
		_ = decodeString(raw, "name", &out.Name)
		out.VersionErr = errors.New("versão não suportada")
		return out, nil
	}
	if field := unknownField(raw, manifestFields); field != "" {
		return out, manifestFieldError{Code: "manifest-field-unknown", Field: field}
	}
	if err := decodeString(raw, "name", &out.Name); err != nil {
		return out, err
	}
	if err := ValidateName(out.Name); err != nil {
		return out, err
	}
	if err := decodeRepositories(raw, &out); err != nil {
		return out, err
	}
	decodeWorkflow(raw, &out)
	return out, nil
}

// unknownField devolve o primeiro campo fora de allowed, em ordem alfabética para que a mensagem
// seja estável.
func unknownField(raw map[string]json.RawMessage, allowed map[string]bool) string {
	found := ""
	for key := range raw {
		if !allowed[key] && (found == "" || key < found) {
			found = key
		}
	}
	return found
}

func decodeManifestObject(data []byte) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var raw map[string]json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errors.New("manifesto não é um objeto")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, errors.New("manifesto possui conteúdo extra")
	}
	return raw, nil
}

func decodeWorkflow(raw map[string]json.RawMessage, out *manifest) {
	value, ok := raw["workflow"]
	if !ok {
		return
	}
	out.WorkflowDeclared = true
	var workflow map[string]json.RawMessage
	if err := json.Unmarshal(value, &workflow); err != nil || len(workflow) != 1 {
		out.WorkflowErr = errors.New("workflow inválido")
	} else if err := decodeString(workflow, "provider", &out.WorkflowProvider); err != nil {
		out.WorkflowErr = err
	} else if strings.TrimSpace(out.WorkflowProvider) == "" {
		out.WorkflowErr = errors.New("workflow inválido")
	}
}

func decodeString(raw map[string]json.RawMessage, key string, target *string) error {
	value, ok := raw[key]
	if !ok {
		return fmt.Errorf("campo %s ausente", key)
	}
	if err := json.Unmarshal(value, target); err != nil || *target == "" {
		return fmt.Errorf("campo %s inválido", key)
	}
	return nil
}

func decodeRepositories(raw map[string]json.RawMessage, out *manifest) error {
	value, ok := raw["repositories"]
	if !ok {
		return manifestFieldError{Code: "manifest-field-missing", Field: "repositories"}
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(value, &entries); err != nil || entries == nil && strings.TrimSpace(string(value)) != "[]" {
		return manifestFieldError{Code: "manifest-field-invalid", Field: "repositories"}
	}
	out.Repositories = []RepositoryEntry{}
	for index, rawEntry := range entries {
		field := fmt.Sprintf("repositories[%d]", index)
		if rawEntry == nil {
			return manifestFieldError{Code: "manifest-field-invalid", Field: field}
		}
		if _, ok := rawEntry["primary"]; ok {
			return manifestFieldError{Code: "repository-primary-removed", Field: field + ".primary"}
		}
		if key := unknownField(rawEntry, repositoryFields); key != "" {
			return manifestFieldError{Code: "manifest-field-unknown", Field: field + "." + key}
		}
		var entry RepositoryEntry
		if decodeString(rawEntry, "name", &entry.Name) != nil {
			return manifestFieldError{Code: "repository-name-invalid", Field: field + ".name"}
		}
		for key, target := range map[string]*string{"origin": &entry.Origin, "path": &entry.Path} {
			if _, ok := rawEntry[key]; ok && decodeString(rawEntry, key, target) != nil {
				return manifestFieldError{Code: "manifest-field-invalid", Field: field + "." + key}
			}
		}
		if code := repositoryNameProblem(entry.Name, out.Repositories, -1); code != "" {
			return manifestFieldError{Code: code, Field: field + ".name"}
		}
		out.Repositories = append(out.Repositories, entry)
	}
	return nil
}

// manifestFile é a forma gravada do manifesto 3, em ordem fixa.
type manifestFile struct {
	Name         string            `json:"name"`
	Version      int               `json:"version"`
	Repositories []RepositoryEntry `json:"repositories"`
	Workflow     *manifestWorkflow `json:"workflow,omitempty"`
}

type manifestWorkflow struct {
	Provider string `json:"provider"`
}

func encodeManifest(data manifest) ([]byte, error) {
	file := manifestFile{Name: data.Name, Version: manifestVersion, Repositories: data.Repositories}
	if file.Repositories == nil {
		file.Repositories = []RepositoryEntry{}
	}
	if data.WorkflowDeclared {
		file.Workflow = &manifestWorkflow{Provider: data.WorkflowProvider}
	}
	content, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(content, '\n'), nil
}

// saveManifest grava o manifesto, recusando um resultado que o próprio Cerne não conseguiria ler.
func saveManifest(path string, data manifest) error {
	content, err := encodeManifest(data)
	if err == nil {
		_, err = parseManifest(content)
	}
	if err != nil {
		return linkFailure("manifest-update-unsafe", "manifesto não pode ser atualizado com segurança", path, "verifique o manifesto e tente novamente")
	}
	if err := writeManifestAtomically(path, content); err != nil {
		return linkFailure("manifest-update-failed", "manifesto não pode ser atualizado com segurança", path, "verifique permissões e tente novamente")
	}
	return nil
}

// manifestReadFailure traduz um erro de leitura do manifesto na falha comum aos comandos que escrevem.
func manifestReadFailure(path string, err error) error {
	var field manifestFieldError
	switch {
	case errors.Is(err, errManifestOutdated):
		return linkFailure("manifest-outdated", manifestOutdatedCause, path, manifestOutdatedCorrection)
	case errors.As(err, &field):
		return LinkFailure{Code: field.Code, Cause: "campo recusado no manifesto", Path: field.Field, Correction: "corrija knowledge/cerne.json"}
	default:
		return linkFailure("manifest-invalid", "manifesto ausente ou inválido", path, "corrija ou restaure knowledge/cerne.json")
	}
}

// openEditableWorkspace localiza o workspace e lê o manifesto para edição, com os diagnósticos
// comuns a link e unlink.
func openEditableWorkspace(start string) (string, string, manifest, error) {
	root, path, err := locateLinkWorkspace(start)
	if err != nil {
		return "", "", manifest{}, err
	}
	data, err := readManifest(path)
	if err != nil {
		return "", "", data, manifestReadFailure(path, err)
	}
	if data.VersionErr != nil {
		return "", "", data, linkFailure("manifest-version-unsupported", "versão do manifesto não suportada", path, manifestVersionCorrection)
	}
	return root, path, data, nil
}

func knowledgePath(root string) string { return filepath.Join(root, "knowledge") }
