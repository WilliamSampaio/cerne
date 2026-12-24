package workspace

import (
	"errors"
	"path/filepath"
	"strings"
)

// RepositoryEntry é um repositório de código registrado no manifesto. Sem Path, a pasta é
// <raiz do workspace>/<Name>; Origin só existe quando o remoto origin foi aceito.
type RepositoryEntry struct {
	Name   string `json:"name"`
	Origin string `json:"origin,omitempty"`
	Path   string `json:"path,omitempty"`
}

var errRepositoryPathInside = errors.New("path dentro do workspace")

// repositoryNameProblem devolve o código da regra de nome violada, ou vazio. skip ignora a própria
// entrada quando ela está sendo substituída.
func repositoryNameProblem(name string, existing []RepositoryEntry, skip int) string {
	if ValidateName(name) != nil {
		return "repository-name-invalid"
	}
	if strings.EqualFold(name, "knowledge") {
		return "repository-name-reserved"
	}
	for index, entry := range existing {
		if index != skip && strings.EqualFold(entry.Name, name) {
			return "repository-name-duplicate"
		}
	}
	return ""
}

// repositoryPath devolve a pasta da entrada. Um path precisa resolver, depois de seguir links
// simbólicos, para fora da raiz: dentro dela, a pasta é o nome.
func repositoryPath(root string, entry RepositoryEntry) (string, error) {
	if entry.Path == "" {
		return filepath.Join(root, entry.Name), nil
	}
	candidate := filepath.FromSlash(entry.Path)
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(root, candidate)
	}
	candidate = filepath.Clean(candidate)
	if samePath(candidate, root) || containsPath(root, candidate) {
		return candidate, errRepositoryPathInside
	}
	return candidate, nil
}

// manifestPathFor grava um path relativo à raiz quando possível e absoluto nos demais casos, como
// em outro volume no Windows.
func manifestPathFor(root, folder string) string {
	if relative, err := filepath.Rel(canonical(root), folder); err == nil {
		return filepath.ToSlash(relative)
	}
	return filepath.Clean(folder)
}

func indexOfRepository(entries []RepositoryEntry, name string) int {
	for index, entry := range entries {
		if strings.EqualFold(entry.Name, name) {
			return index
		}
	}
	return -1
}

// LinkRequest pede o vínculo de uma pasta. Name vazio usa o nome da pasta. ReadOrigin e
// ValidateOrigin, quando presentes, gravam a origem aceita.
type LinkRequest struct {
	PathInput      string
	Name           string
	Replace        bool
	ReadOrigin     ReadOrigin
	ValidateOrigin ValidateOrigin
}

// LinkResult descreve o desfecho comunicado ao usuário, sem a origem.
type LinkResult struct {
	ProjectName string
	Name        string
	// PreviousFolder é a pasta substituída por --replace; Folder, a pasta vinculada.
	PreviousFolder string
	Folder         string
	Changed        bool
	Origin         OriginOutcome
	// OriginRemoved informa que a troca descartou a origem do repositório anterior.
	OriginRemoved bool
}

// Link registra no manifesto um repositório Git local. Dentro do workspace, a pasta precisa estar na
// raiz e ter o nome do repositório; fora dele, o path é gravado. Revincular o mesmo repositório só
// atualiza a origem.
func Link(start string, request LinkRequest, inspect LinkGitInspect) (LinkResult, error) {
	root, manifestPath, data, err := openEditableWorkspace(start)
	if err != nil {
		return LinkResult{}, err
	}
	if data.WorkflowErr != nil {
		return LinkResult{}, linkFailure("workflow-invalid", "workflow inválido no manifesto", manifestPath, "corrija o objeto workflow.provider")
	}
	if inspect == nil {
		return LinkResult{}, linkFailure("git-unavailable", "Git indisponível", "", "instale o Git e disponibilize-o no PATH")
	}
	knowledge := knowledgePath(root)
	if err := regularDir(knowledge); err != nil {
		return LinkResult{}, linkFailure("knowledge-missing", "repositório de conhecimento não encontrado", knowledge, "restaure o diretório knowledge")
	}
	candidate, err := resolveLinkPath(start, request.PathInput)
	if err != nil {
		return LinkResult{}, err
	}
	name := request.Name
	if name == "" {
		name = filepath.Base(candidate)
	}
	index := indexOfRepository(data.Repositories, name)
	if err := linkNameFailure(name, data.Repositories, index); err != nil {
		return LinkResult{}, err
	}
	entryPath, err := linkPlacement(root, candidate, name)
	if err != nil {
		return LinkResult{}, err
	}
	candidateFacts, err := validLinkRepository(inspect, candidate)
	if err != nil {
		return LinkResult{}, err
	}
	knowledgeFacts, err := validLinkRepository(inspect, knowledge)
	if err != nil {
		return LinkResult{}, linkFailure("knowledge-invalid", "repositório knowledge inválido", knowledge, "inicialize ou restaure knowledge como repositório Git local")
	}

	result := LinkResult{ProjectName: data.Name, Name: name, Folder: candidate}
	entry := RepositoryEntry{Name: name, Path: entryPath}
	if index >= 0 {
		previous := data.Repositories[index]
		previousFolder, pathErr := repositoryPath(root, previous)
		if pathErr == nil && linkSameSource(inspect, previousFolder, candidate) {
			entry = previous
		} else if !request.Replace {
			return LinkResult{}, linkFailure("repository-already-registered", "outro repositório já está registrado como "+name, previousFolder, "execute novamente com --replace para substituir apenas a referência do manifesto")
		} else {
			result.PreviousFolder = previousFolder
			result.OriginRemoved = previous.Origin != ""
		}
	}
	existing := workspaceNamedFacts(inspect, root, knowledge, knowledgeFacts, data, name)
	if err := validateRepositorySeparation(candidate, candidateFacts, existing); err != nil {
		return LinkResult{}, err
	}

	// Sem remoto aceito, revincular o mesmo repositório preserva a origem gravada.
	origin, outcome := recordedOrigin(candidate, request.ReadOrigin, request.ValidateOrigin)
	result.Origin = outcome
	if outcome == OriginRecorded {
		entry.Origin = origin
		result.OriginRemoved = false
	}
	if index >= 0 && entry == data.Repositories[index] {
		return result, nil
	}
	if index >= 0 {
		data.Repositories[index] = entry
	} else {
		data.Repositories = append(data.Repositories, entry)
	}
	if err := saveManifest(manifestPath, data); err != nil {
		return LinkResult{}, err
	}
	result.Changed = true
	return result, nil
}

func linkNameFailure(name string, entries []RepositoryEntry, index int) error {
	if index >= 0 && entries[index].Name != name {
		return linkFailure("repository-name-duplicate", "nome já registrado no workspace", entries[index].Name, "use o nome registrado ou escolha outro")
	}
	switch repositoryNameProblem(name, entries, index) {
	case "repository-name-invalid":
		return linkFailure("repository-name-invalid", "nome de repositório inválido", name, "use de 1 a 255 caracteres ASCII, comece por letra ou número e evite espaços e separadores de caminho")
	case "repository-name-reserved":
		return linkFailure("repository-name-reserved", "nome reservado para o repositório de conhecimento", name, "escolha um nome diferente de knowledge")
	case "repository-name-duplicate":
		return linkFailure("repository-name-duplicate", "nome já registrado no workspace", name, "escolha outro nome ou remova o registro existente")
	}
	return nil
}

// linkPlacement devolve o path a gravar: vazio para uma pasta da raiz com o nome do repositório,
// relativo à raiz (ou absoluto) para uma pasta fora do workspace.
func linkPlacement(root, candidate, name string) (string, error) {
	if !samePath(candidate, root) && !containsPath(root, candidate) {
		return manifestPathFor(root, candidate), nil
	}
	if !samePath(filepath.Dir(candidate), root) {
		return "", linkFailure("repository-not-at-root", "dentro do workspace, o repositório precisa estar na raiz", candidate, "mova a pasta para a raiz do workspace ou para fora dele")
	}
	if filepath.Base(candidate) != name {
		return "", linkFailure("repository-folder-name", "dentro do workspace, a pasta precisa ter o nome do repositório", candidate, "renomeie a pasta para "+name)
	}
	return "", nil
}

// RemoveRepositoryResult descreve a remoção comunicada ao usuário.
type RemoveRepositoryResult struct {
	ProjectName string
	Name        string
	RemovedPath string
}

// RemoveRepository desvincula um repositório do manifesto. Não inspeciona Git e não toca a pasta: é
// o caminho suportado para limpar um vínculo quebrado sem editar o manifesto à mão.
func RemoveRepository(start string, name string) (RemoveRepositoryResult, error) {
	root, manifestPath, data, err := openEditableWorkspace(start)
	if err != nil {
		return RemoveRepositoryResult{}, err
	}
	index := indexOfRepository(data.Repositories, name)
	if index < 0 || data.Repositories[index].Name != name {
		return RemoveRepositoryResult{}, linkFailure("repository-not-registered", "repositório não registrado no workspace", name, "use um nome listado por cerne status")
	}
	removed := data.Repositories[index]
	folder, _ := repositoryPath(root, removed)
	data.Repositories = append(data.Repositories[:index], data.Repositories[index+1:]...)
	if err := saveManifest(manifestPath, data); err != nil {
		return RemoveRepositoryResult{}, err
	}
	return RemoveRepositoryResult{ProjectName: data.Name, Name: name, RemovedPath: folder}, nil
}
