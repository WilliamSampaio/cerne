package workspace

import (
	"path"
	"path/filepath"
	"strings"
)

// SourceDeclared indica que o repositório principal vem da origem declarada no manifesto.
const SourceDeclared SourceMode = "declared"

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

// RestoredRepository é um repositório adicional obtido pela restauração.
type RestoredRepository struct {
	Name string
	Path string
}

// planDeclaredClones monta o plano completo e o valida antes de qualquer clone de código. O primeiro
// item é o principal quando ele também vem do manifesto; primaryDestination é o destino do principal
// quando ele for clonado, ou vazio quando for um repositório local externo.
func planDeclaredClones(data manifest, mode SourceMode, primaryDestination string, declared *DeclaredOrigins) ([]PlannedClone, error) {
	var clones []PlannedClone
	if mode == SourceDeclared {
		if data.SourceOrigin == "" {
			return nil, restoreFailure("origin-not-declared", "o manifesto não declara a origem do repositório principal", "informe --clone <origem-source> ou --source <caminho>")
		}
		clones = append(clones, PlannedClone{Name: primaryRepositoryName, Origin: data.SourceOrigin, Destination: primaryDestination})
	}
	if mode == SourceDeclared || declared != nil {
		for _, entry := range data.Repositories {
			relative, err := portableRestoreSource(entry.Path)
			if entry.Origin == "" || err != nil {
				continue
			}
			clones = append(clones, PlannedClone{Name: entry.Name, Origin: entry.Origin, Destination: workspaceRelative(relative)})
		}
	}

	occupied := []string{"knowledge"}
	if mode == SourceClone {
		occupied = append(occupied, primaryDestination)
	}
	for _, clone := range clones {
		if declared.Validate(clone.Origin) != nil {
			failure := restoreFailure("declared-origin-invalid", "origem declarada não é permitida", "corrija a origem no knowledge com cerne origin set ou cerne origin unset")
			failure.Repository = clone.Name
			return nil, failure
		}
		for _, other := range occupied {
			if relativePathsOverlap(other, clone.Destination) {
				failure := restoreFailure("restore-destinations-conflict", "destinos dos repositórios coincidem ou se sobrepõem", "corrija os caminhos dos repositórios no manifesto")
				failure.Repository = clone.Name
				return nil, failure
			}
		}
		occupied = append(occupied, clone.Destination)
	}
	return clones, nil
}

func workspaceRelative(manifestPath string) string {
	return path.Clean(strings.TrimPrefix(manifestPath, "../"))
}

// relativePathsOverlap ignora maiúsculas para proteger também sistemas de arquivos que não as
// diferenciam: um plano aceito em um sistema vale nos demais.
func relativePathsOverlap(left, right string) bool {
	left, right = strings.ToLower(left)+"/", strings.ToLower(right)+"/"
	return strings.HasPrefix(left, right) || strings.HasPrefix(right, left)
}

// validateRestoredSet confere todos os repositórios obtidos e a separação entre cada par.
func validateRestoredSet(inspect LinkGitInspect, knowledge, source string, additional []RestoredRepository) error {
	knowledgeFacts, err := validLinkRepository(inspect, knowledge)
	if err != nil {
		return err
	}
	existing := []namedFacts{{Name: "knowledge", Path: knowledge, Facts: knowledgeFacts}}
	repositories := append([]RestoredRepository{{Name: primaryRepositoryName, Path: source}}, additional...)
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

// missingRepositories lista os adicionais registrados que não estão disponíveis no caminho do
// manifesto depois da restauração.
func missingRepositories(inspect LinkGitInspect, knowledge string, data manifest) []RepositoryEntry {
	var missing []RepositoryEntry
	for _, entry := range data.Repositories {
		repository, err := validateSourcePath(knowledge, entry.Path)
		if err == nil {
			_, err = validLinkRepository(inspect, repository)
		}
		if err != nil {
			missing = append(missing, RepositoryEntry{Name: entry.Name, Path: entry.Path})
		}
	}
	return missing
}

func stagedPath(root, relative string) string {
	return filepath.Join(root, filepath.FromSlash(relative))
}
