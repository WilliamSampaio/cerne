package workspace

import (
	"encoding/json"
	"errors"
	"os"
)

// MigrateResult descreve a conversão comunicada ao usuário.
type MigrateResult struct {
	ProjectName string
	Changed     bool
}

// Migrate converte knowledge/cerne.json do formato 1, com source em campo próprio, para o formato 2.
// Não usa Git nem exige que os repositórios existam no disco, para permitir a conversão de um
// knowledge recém-clonado. Toda a leitura do formato 1 fica neste arquivo.
func Migrate(start string) (MigrateResult, error) {
	_, path, err := locateLinkWorkspace(start)
	if err != nil {
		return MigrateResult{}, err
	}
	invalid := linkFailure("manifest-invalid", "manifesto ausente ou inválido", path, "corrija ou restaure knowledge/cerne.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return MigrateResult{}, invalid
	}
	current, err := parseManifest(data)
	if err == nil {
		if current.VersionErr != nil {
			return MigrateResult{}, linkFailure("manifest-version-unsupported", "versão do manifesto não suportada", path, manifestVersionCorrection)
		}
		return MigrateResult{ProjectName: current.Name}, nil
	}
	if !errors.Is(err, errManifestOutdated) {
		return MigrateResult{}, invalid
	}

	raw, err := decodeManifestObject(data)
	if err != nil {
		return MigrateResult{}, invalid
	}
	var source string
	if err := decodeString(raw, "source", &source); err != nil {
		return MigrateResult{}, invalid
	}
	additional, err := decodeRawEntries(raw)
	if err != nil {
		return MigrateResult{}, invalid
	}
	for _, entry := range additional {
		if _, ok := entry["primary"]; ok {
			return MigrateResult{}, linkFailure("manifest-mixed", "manifesto mistura os formatos anterior e novo", path, "remova o campo primary das entradas de repositories e tente novamente")
		}
		if _, ok := entry["origin"]; ok {
			return MigrateResult{}, linkFailure("migration-origin-present", "entrada de repositories já contém o campo origin", path, "remova o campo e, após a conversão, declare a origem com cerne origin set <nome>")
		}
	}

	primary := map[string]json.RawMessage{
		"name": rawString(primaryRepositoryName), "path": rawString(source), "primary": json.RawMessage("true"),
	}
	delete(raw, "source")
	raw["version"] = json.RawMessage("2")
	edit := editableManifest{raw: raw, entries: append([]map[string]json.RawMessage{primary}, additional...)}
	content, err := edit.encode()
	if err != nil {
		return MigrateResult{}, invalid
	}
	converted, err := parseManifest(content)
	if err != nil {
		return MigrateResult{}, invalid
	}
	if err := edit.save(path); err != nil {
		return MigrateResult{}, err
	}
	return MigrateResult{ProjectName: converted.Name, Changed: true}, nil
}
