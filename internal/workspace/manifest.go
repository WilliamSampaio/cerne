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

// errManifestOutdated identifica o formato 1, em que source era um campo próprio. Somente Migrate o
// lê; os demais comandos orientam a conversão.
var errManifestOutdated = errors.New("manifesto em formato anterior")

const (
	manifestOutdatedCause      = "manifesto em formato anterior"
	manifestOutdatedCorrection = "execute cerne migrate para converter knowledge/cerne.json"
	manifestVersionCorrection  = "use uma versão do Cerne compatível com o manifesto"
)

type manifest struct {
	Name string
	// Source e SourceOrigin descrevem a entrada principal; Repositories contém somente as demais.
	Source           string
	SourceOrigin     string
	Repositories     []RepositoryEntry
	VersionErr       error
	WorkflowDeclared bool
	WorkflowProvider string
	WorkflowErr      error
}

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
	switch manifestVersion(raw) {
	case "", "1":
		return manifest{}, errManifestOutdated
	case "2":
	default:
		_ = decodeString(raw, "name", &out.Name)
		out.VersionErr = errors.New("versão não suportada")
		return out, nil
	}
	if err := decodeString(raw, "name", &out.Name); err != nil {
		return out, err
	}
	if err := ValidateName(out.Name); err != nil {
		return out, err
	}
	if _, mixed := raw["source"]; mixed {
		return out, errors.New("campo source não pertence ao formato 2")
	}
	if err := decodeRepositories(raw, &out); err != nil {
		return out, err
	}
	decodeWorkflow(raw, &out)
	return out, nil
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

// manifestVersion devolve o texto JSON de version, ou vazio quando o campo não existe.
func manifestVersion(raw map[string]json.RawMessage) string {
	return strings.TrimSpace(string(raw["version"]))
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

// decodeRepositories separa a entrada principal das adicionais, preservando a ordem destas.
func decodeRepositories(raw map[string]json.RawMessage, out *manifest) error {
	entries, err := decodeRawEntries(raw)
	if err != nil {
		return err
	}
	primaries := 0
	for index, rawEntry := range entries {
		fail := func(err error) error { return fmt.Errorf("repositories[%d]: %w", index, err) }
		entry, primary, err := decodeRepositoryEntry(rawEntry)
		if err != nil {
			return fail(err)
		}
		if primary {
			if entry.Name != primaryRepositoryName {
				return fail(errors.New("o repositório principal deve se chamar source"))
			}
			primaries++
			out.Source, out.SourceOrigin = entry.Path, entry.Origin
			continue
		}
		if err := validateRepositoryName(entry.Name, out.Repositories); err != nil {
			return fail(err)
		}
		out.Repositories = append(out.Repositories, entry)
	}
	if primaries != 1 {
		return errors.New("repositories deve ter exatamente um repositório principal")
	}
	return nil
}

func decodeRawEntries(raw map[string]json.RawMessage) ([]map[string]json.RawMessage, error) {
	value, ok := raw["repositories"]
	if !ok {
		return nil, nil
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(value, &entries); err != nil {
		return nil, errors.New("campo repositories inválido")
	}
	for index, entry := range entries {
		if entry == nil {
			return nil, fmt.Errorf("repositories[%d]: entrada inválida", index)
		}
	}
	return entries, nil
}

func decodeRepositoryEntry(raw map[string]json.RawMessage) (RepositoryEntry, bool, error) {
	var entry RepositoryEntry
	if err := decodeString(raw, "name", &entry.Name); err != nil {
		return entry, false, err
	}
	if err := decodeString(raw, "path", &entry.Path); err != nil {
		return entry, false, err
	}
	// O ponteiro distingue null, que json.Unmarshal aceitaria em silêncio, de um valor do tipo certo.
	if value, ok := raw["origin"]; ok {
		var origin *string
		if err := json.Unmarshal(value, &origin); err != nil || origin == nil {
			return entry, false, errors.New("campo origin inválido")
		}
		entry.Origin = *origin
	}
	primary := false
	if value, ok := raw["primary"]; ok {
		var declared *bool
		if err := json.Unmarshal(value, &declared); err != nil || declared == nil {
			return entry, false, errors.New("campo primary inválido")
		}
		primary = *declared
	}
	return entry, primary, nil
}

// editableManifest guarda o JSON bruto para que as gravações preservem campos desconhecidos, no
// topo e dentro de cada entrada.
type editableManifest struct {
	manifest
	raw     map[string]json.RawMessage
	entries []map[string]json.RawMessage
}

func readEditableManifest(path string) (editableManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return editableManifest{}, err
	}
	base, err := parseManifest(data)
	if err != nil {
		return editableManifest{}, err
	}
	raw, err := decodeManifestObject(data)
	if err != nil {
		return editableManifest{}, err
	}
	edit := editableManifest{manifest: base, raw: raw}
	if base.VersionErr == nil {
		if edit.entries, err = decodeRawEntries(raw); err != nil {
			return editableManifest{}, err
		}
	}
	return edit, nil
}

func (edit *editableManifest) entry(name string) map[string]json.RawMessage {
	for _, entry := range edit.entries {
		var current string
		if json.Unmarshal(entry["name"], &current) == nil && current == name {
			return entry
		}
	}
	return nil
}

func (edit *editableManifest) remove(name string) {
	kept := make([]map[string]json.RawMessage, 0, len(edit.entries))
	target := edit.entry(name)
	for _, entry := range edit.entries {
		if target != nil && string(entry["name"]) == string(target["name"]) {
			continue
		}
		kept = append(kept, entry)
	}
	edit.entries = kept
}

func (edit *editableManifest) encode() ([]byte, error) {
	encoded, err := json.Marshal(edit.entries)
	if err != nil {
		return nil, err
	}
	edit.raw["repositories"] = encoded
	content, err := json.MarshalIndent(edit.raw, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(content, '\n'), nil
}

// save grava o manifesto editado, recusando um resultado que o próprio Cerne não conseguiria ler.
func (edit *editableManifest) save(path string) error {
	content, err := edit.encode()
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

func rawString(value string) json.RawMessage {
	encoded, _ := json.Marshal(value) // uma string sempre é serializável
	return encoded
}

// openEditableWorkspace localiza o workspace e lê o manifesto para edição, com os diagnósticos
// comuns a link, unlink e origin.
func openEditableWorkspace(start string) (string, string, editableManifest, error) {
	root, path, err := locateLinkWorkspace(start)
	if err != nil {
		return "", "", editableManifest{}, err
	}
	data, err := readEditableManifest(path)
	if errors.Is(err, errManifestOutdated) {
		return "", "", data, linkFailure("manifest-outdated", manifestOutdatedCause, path, manifestOutdatedCorrection)
	}
	if err != nil {
		return "", "", data, linkFailure("manifest-invalid", "manifesto ausente ou inválido", path, "corrija ou restaure knowledge/cerne.json")
	}
	if data.VersionErr != nil {
		return "", "", data, linkFailure("manifest-version-unsupported", "versão do manifesto não suportada", path, manifestVersionCorrection)
	}
	return root, path, data, nil
}

func knowledgePath(root string) string { return filepath.Join(root, "knowledge") }
