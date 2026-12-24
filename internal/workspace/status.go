package workspace

import (
	"errors"
	"os"
	"path/filepath"
)

const (
	RepositoryClean   = "clean"
	RepositoryPending = "pending"
	// RepositoryInvalid marca um repositório registrado que não pôde ser inspecionado. knowledge
	// nunca produz este estado: ele continua falhando duro.
	RepositoryInvalid = "invalid"
)

type GitRepositoryStatus struct {
	Path           string
	Branch         string
	Commit         string
	ModifiedCount  int
	StagedCount    int
	UntrackedCount int
}

type RepositoryReport struct {
	Name           string
	Path           string
	Branch         string
	Commit         string
	State          string
	ModifiedCount  int
	StagedCount    int
	UntrackedCount int
	// Origin compara a origem gravada com o remoto atual; vazio quando não foi verificada.
	Origin OriginState
}

type WorkspaceReport struct {
	ProjectName  string
	Root         string
	Repositories []RepositoryReport
}

type GitStatus func(string) (GitRepositoryStatus, error)

type RepositoryParticipant struct {
	Name string
	Path string
	// Additional distingue um repositório registrado no manifesto do knowledge.
	Additional bool
	// Broken marca uma entrada registrada cujo caminho não pôde ser resolvido no disco.
	Broken bool
	// PathInside marca um path que resolve para dentro do workspace; a entrada também é Broken.
	PathInside bool
	entry      RepositoryEntry
}

type StatusFailure struct {
	Code       string
	Cause      string
	Path       string
	Correction string
}

func (failure StatusFailure) Error() string {
	if failure.Path == "" {
		return failure.Cause
	}
	return failure.Cause + ": " + failure.Path
}

func CurrentStatus(start string, collect GitStatus) (WorkspaceReport, error) {
	return CurrentStatusWithOrigins(start, collect, nil, nil)
}

// CurrentStatusWithOrigins também compara a origem gravada de cada repositório presente com o remoto
// atual, sem gravar.
func CurrentStatusWithOrigins(start string, collect GitStatus, read ReadOrigin, validate ValidateOrigin) (WorkspaceReport, error) {
	root, manifestPath, err := locateWorkspace(start)
	if err != nil {
		return WorkspaceReport{}, err
	}
	data, err := readManifest(manifestPath)
	var field manifestFieldError
	if errors.Is(err, errManifestOutdated) {
		return WorkspaceReport{}, statusFailure("manifest-outdated", manifestOutdatedCause, manifestPath, manifestOutdatedCorrection)
	}
	if errors.As(err, &field) {
		return WorkspaceReport{}, StatusFailure{Code: field.Code, Cause: "campo recusado no manifesto", Path: field.Field, Correction: "corrija knowledge/cerne.json"}
	}
	if err != nil {
		return WorkspaceReport{}, statusFailure("manifest-invalid", "manifesto ausente ou inválido", manifestPath, "corrija ou restaure knowledge/cerne.json")
	}
	if data.VersionErr != nil {
		return WorkspaceReport{}, statusFailure("manifest-version-unsupported", "versão do manifesto não suportada", manifestPath, manifestVersionCorrection)
	}
	if data.WorkflowErr != nil {
		return WorkspaceReport{}, statusFailure("workflow-invalid", "workflow inválido no manifesto", manifestPath, "corrija o objeto workflow.provider")
	}
	knowledge := filepath.Join(root, "knowledge")
	if err := regularDir(knowledge); err != nil {
		return WorkspaceReport{}, statusFailure("knowledge-missing", "repositório de conhecimento não encontrado", knowledge, "restaure o diretório knowledge")
	}
	if collect == nil {
		return WorkspaceReport{}, statusFailure("git-unavailable", "Git indisponível", "", "instale o Git e disponibilize-o no PATH")
	}

	participants := append([]RepositoryParticipant{{Name: "knowledge", Path: knowledge}}, registeredRepositories(root, data, nil)...)
	reports := make([]RepositoryReport, 0, len(participants))
	for _, repository := range participants {
		if repository.Broken {
			reports = append(reports, RepositoryReport{Name: repository.Name, Path: repository.Path, State: RepositoryInvalid})
			continue
		}
		status, err := collect(repository.Path)
		if err != nil {
			// knowledge continua abortando; uma entrada registrada é reportada inválida.
			if !repository.Additional {
				return WorkspaceReport{}, statusFailure("git-status-failed", "não foi possível consultar o repositório Git", repository.Path, "verifique se o diretório é um repositório Git local válido")
			}
			reports = append(reports, RepositoryReport{Name: repository.Name, Path: canonical(repository.Path), State: RepositoryInvalid})
			continue
		}
		report := repositoryReport(repository.Name, repository.Path, status)
		if repository.Additional && read != nil && validate != nil {
			report.Origin = CompareOrigin(repository.Path, repository.entry, read, validate)
		}
		reports = append(reports, report)
	}
	return WorkspaceReport{ProjectName: data.Name, Root: root, Repositories: reports}, nil
}

func locateWorkspace(start string) (string, string, error) {
	current, err := filepath.Abs(start)
	if err != nil {
		return "", "", statusFailure("workspace-not-found", "workspace Cerne não localizado", start, "crie um workspace com cerne init <nome-do-projeto> ou restaure um com cerne restore <origem-knowledge>")
	}
	if info, err := os.Stat(current); err == nil && !info.IsDir() {
		current = filepath.Dir(current)
	}

	candidate := ""
	for {
		manifestPath := filepath.Join(current, "knowledge", "cerne.json")
		if _, err := os.Stat(manifestPath); err == nil || !errors.Is(err, os.ErrNotExist) {
			return canonical(current), manifestPath, nil
		}
		if candidate == "" && looksLikeWorkspace(current) {
			candidate = current
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	if candidate != "" {
		path := filepath.Join(candidate, "knowledge", "cerne.json")
		return "", "", statusFailure("manifest-missing", "manifesto Cerne ausente", path, "restaure knowledge/cerne.json ou execute em outro workspace")
	}
	return "", "", statusFailure("workspace-not-found", "workspace Cerne não localizado", start, "crie um workspace com cerne init <nome-do-projeto> ou restaure um com cerne restore <origem-knowledge>")
}

func looksLikeWorkspace(root string) bool {
	return regularDir(filepath.Join(root, "knowledge")) == nil
}

func repositoryReport(name, path string, status GitRepositoryStatus) RepositoryReport {
	state := RepositoryClean
	if status.ModifiedCount+status.StagedCount+status.UntrackedCount > 0 {
		state = RepositoryPending
	}
	return RepositoryReport{
		Name:           name,
		Path:           canonical(path),
		Branch:         status.Branch,
		Commit:         status.Commit,
		State:          state,
		ModifiedCount:  status.ModifiedCount,
		StagedCount:    status.StagedCount,
		UntrackedCount: status.UntrackedCount,
	}
}

func statusFailure(code, cause, path, correction string) StatusFailure {
	if path != "" {
		path = filepath.Clean(path)
	}
	return StatusFailure{Code: code, Cause: cause, Path: path, Correction: correction}
}

// registeredRepositories resolve as entradas do manifesto contra o disco.
//
// names == nil devolve todas as entradas, a semântica de `cerne status` e `cerne doctor`, que
// relatam o workspace inteiro. names não-nil devolve apenas as nomeadas, preservando o Princípio V
// para consumidores que entregam contexto a agentes.
//
// Uma entrada que não resolve é devolvida com Broken, nunca omitida: o chamador precisa saber que
// ela existe para reportá-la.
func registeredRepositories(root string, data manifest, names []string) []RepositoryParticipant {
	selected := map[string]bool{}
	for _, name := range names {
		selected[name] = true
	}
	participants := make([]RepositoryParticipant, 0, len(data.Repositories))
	for _, entry := range data.Repositories {
		if names != nil && !selected[entry.Name] {
			continue
		}
		participant := RepositoryParticipant{Name: entry.Name, Additional: true, entry: entry}
		path, err := repositoryPath(root, entry)
		participant.Path = path
		switch {
		case err != nil:
			participant.Broken, participant.PathInside = true, true
		case entry.Path == "" && regularDir(path) != nil, entry.Path != "" && regularDir(canonical(path)) != nil:
			participant.Broken = true
		default:
			participant.Path = canonical(path)
		}
		participants = append(participants, participant)
	}
	return participants
}

// registeredRepositoryNames devolve os nomes registrados, na ordem do manifesto.
func registeredRepositoryNames(data manifest) []string {
	names := make([]string, 0, len(data.Repositories))
	for _, entry := range data.Repositories {
		names = append(names, entry.Name)
	}
	return names
}
