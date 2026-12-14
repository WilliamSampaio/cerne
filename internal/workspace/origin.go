package workspace

import (
	"errors"
)

// Erros que o leitor de origem informa ao domínio. Nenhum deles carrega o valor do remoto.
var (
	ErrOriginNotFound  = errors.New("remoto origin ausente")
	ErrOriginAmbiguous = errors.New("remoto origin ambíguo")
)

// ReadOrigin lê o remoto origin configurado localmente, sem acesso à rede.
type ReadOrigin func(path string) (string, error)

// ValidateOrigin aceita somente origens remotas permitidas e sem credenciais.
type ValidateOrigin func(origin string) error

// OriginResult descreve o desfecho sem expor a origem.
type OriginResult struct {
	ProjectName string
	Name        string
	Changed     bool
}

// SetOrigin declara no manifesto a origem do repositório indicado, lida do remoto origin local.
func SetOrigin(start, name string, inspect LinkGitInspect, read ReadOrigin, validate ValidateOrigin) (OriginResult, error) {
	root, path, data, err := openEditableWorkspace(start)
	if err != nil {
		return OriginResult{}, err
	}
	entry, err := registeredEntry(data, name)
	if err != nil {
		return OriginResult{}, err
	}
	if inspect == nil || read == nil || validate == nil {
		return OriginResult{}, linkFailure("git-unavailable", "Git indisponível", "", "instale o Git e disponibilize-o no PATH")
	}
	knowledge := knowledgePath(root)
	repository, err := validateSourcePath(knowledge, entry.Path)
	if err == nil {
		_, err = validLinkRepository(inspect, repository)
	}
	if err != nil {
		return OriginResult{}, linkFailure("repository-invalid", "repositório registrado está ausente ou inválido", manifestSourcePath(knowledge, entry.Path), "restaure o repositório ou corrija o vínculo com cerne link")
	}
	origin, err := read(repository)
	switch {
	case errors.Is(err, ErrOriginNotFound):
		return OriginResult{}, linkFailure("origin-not-found", "repositório sem remoto origin", repository, "configure o remoto origin no repositório e tente novamente")
	case errors.Is(err, ErrOriginAmbiguous):
		return OriginResult{}, linkFailure("origin-ambiguous", "remoto origin possui mais de uma URL", repository, "mantenha uma única URL em remote.origin.url")
	case err != nil:
		return OriginResult{}, linkFailure("origin-unreadable", "não foi possível ler o remoto origin", repository, "verifique a configuração Git do repositório")
	}
	if validate(origin) != nil {
		return OriginResult{}, linkFailure("origin-not-allowed", "remoto origin não pode ser declarado", repository, "use uma origem https ou ssh sem credenciais, query ou fragmento")
	}
	result := OriginResult{ProjectName: data.Name, Name: name}
	if entry.Origin == origin {
		return result, nil
	}
	data.entry(name)["origin"] = rawString(origin)
	if err := data.save(path); err != nil {
		return OriginResult{}, err
	}
	result.Changed = true
	return result, nil
}

// UnsetOrigin remove a origem declarada. Não inspeciona Git: funciona mesmo com o repositório ausente.
func UnsetOrigin(start, name string) (OriginResult, error) {
	_, path, data, err := openEditableWorkspace(start)
	if err != nil {
		return OriginResult{}, err
	}
	if _, err := registeredEntry(data, name); err != nil {
		return OriginResult{}, err
	}
	result := OriginResult{ProjectName: data.Name, Name: name}
	entry := data.entry(name)
	if _, declared := entry["origin"]; !declared {
		return result, nil
	}
	delete(entry, "origin")
	if err := data.save(path); err != nil {
		return OriginResult{}, err
	}
	result.Changed = true
	return result, nil
}

func registeredEntry(data editableManifest, name string) (RepositoryEntry, error) {
	if name == primaryRepositoryName {
		return RepositoryEntry{Name: name, Path: data.Source, Origin: data.SourceOrigin}, nil
	}
	if index := indexOfRepository(data.Repositories, name); index >= 0 {
		return data.Repositories[index], nil
	}
	return RepositoryEntry{}, linkFailure("repository-not-registered", "repositório não registrado no workspace", name, "use source ou um nome listado por cerne status")
}
