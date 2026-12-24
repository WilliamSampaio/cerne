package workspace

import (
	"path/filepath"
)

// PlannedClone é um repositório que a restauração pretende clonar a partir do manifesto.
// Destination é relativo à raiz do workspace e usa barras.
type PlannedClone struct {
	Name        string
	Origin      string
	Destination string
}

// RestorePlan é o que o usuário autoriza antes do primeiro clone baseado no manifesto.
type RestorePlan struct {
	WorkspaceName string
	Clones        []PlannedClone
}

// DeclaredOrigins reúne o que a restauração precisa para usar origens do manifesto. Preauthorized
// indica a autorização prévia por flag; Authorize sempre recebe o plano e decide se prossegue.
type DeclaredOrigins struct {
	Preauthorized bool
	Validate      ValidateOrigin
	Authorize     func(RestorePlan) bool
}

func (declared *DeclaredOrigins) ready() bool {
	return declared != nil && declared.Validate != nil && declared.Authorize != nil
}

// RestoredRepository é um repositório obtido pela restauração.
type RestoredRepository struct {
	Name string
	Path string
}

// planDeclaredClones monta o plano completo e o valida antes de qualquer clone: os repositórios com
// origem e sem path, cada um em <raiz>/<name>. Os demais ficam para cerne link.
func planDeclaredClones(data manifest, declared *DeclaredOrigins) ([]PlannedClone, error) {
	var clones []PlannedClone
	for _, entry := range data.Repositories {
		if entry.Origin == "" || entry.Path != "" {
			continue
		}
		if declared.Validate(entry.Origin) != nil {
			failure := restoreFailure("declared-origin-invalid", "origem declarada não é permitida", "corrija a origem no knowledge com cerne link ou remova-a do manifesto")
			failure.Repository = entry.Name
			return nil, failure
		}
		clones = append(clones, PlannedClone{Name: entry.Name, Origin: entry.Origin, Destination: entry.Name})
	}
	return clones, nil
}

// validateRestoredSet confere todos os repositórios obtidos e a separação entre cada par.
func validateRestoredSet(inspect LinkGitInspect, knowledge string, repositories []RestoredRepository) error {
	knowledgeFacts, err := validLinkRepository(inspect, knowledge)
	if err != nil {
		return err
	}
	existing := []namedFacts{{Name: "knowledge", Path: knowledge, Facts: knowledgeFacts}}
	for _, repository := range repositories {
		current := canonical(repository.Path)
		facts, err := validLinkRepository(inspect, current)
		if err == nil {
			err = validateRepositorySeparation(current, facts, existing)
		}
		if err != nil {
			return err
		}
		existing = append(existing, namedFacts{Name: repository.Name, Path: current, Facts: facts})
	}
	return nil
}

// missingRepositories lista os registrados que não estão no disco depois da restauração.
func missingRepositories(root string, data manifest) []RepositoryEntry {
	var missing []RepositoryEntry
	for index, participant := range registeredRepositories(root, data, nil) {
		if participant.Broken {
			missing = append(missing, data.Repositories[index])
		}
	}
	return missing
}

func stagedPath(root, relative string) string {
	return filepath.Join(root, filepath.FromSlash(relative))
}
