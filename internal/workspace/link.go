package workspace

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type LinkRepositoryFacts struct {
	RequestedPath string
	WorktreeRoot  string
	CommonDir     string
	IsBare        bool
	HasWorktree   bool
}

type LinkGitInspect func(string) (LinkRepositoryFacts, error)

type LinkFailure struct {
	Code       string
	Cause      string
	Path       string
	Correction string
}

func (failure LinkFailure) Error() string {
	if failure.Path == "" {
		return failure.Cause
	}
	return failure.Cause + ": " + failure.Path
}

var replaceManifestFile = atomicReplaceFile

func locateLinkWorkspace(start string) (string, string, error) {
	current, err := filepath.Abs(start)
	if err != nil {
		return "", "", linkFailure("workspace-not-found", "workspace Cerne não localizado", start, "crie um workspace com cerne init <nome-do-projeto> ou restaure um com cerne restore <origem-knowledge>")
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
		return "", "", linkFailure("manifest-missing", "manifesto Cerne ausente", path, "restaure knowledge/cerne.json ou execute em outro workspace")
	}
	return "", "", linkFailure("workspace-not-found", "workspace Cerne não localizado", start, "crie um workspace com cerne init <nome-do-projeto> ou restaure um com cerne restore <origem-knowledge>")
}

func resolveLinkPath(start, input string) (string, error) {
	if input == "" {
		return "", linkFailure("source-path-missing", "caminho source não informado", "", "informe um diretório de repositório Git local")
	}
	path := input
	if !filepath.IsAbs(path) {
		path = filepath.Join(start, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", linkFailure("source-path-invalid", "caminho source inválido", input, "informe um caminho relativo ou absoluto válido")
	}
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", linkFailure("source-path-not-found", "caminho source inexistente", abs, "informe um diretório existente")
		}
		return "", linkFailure("source-path-inaccessible", "caminho source inacessível", abs, "verifique permissões do caminho informado")
	}
	if !info.IsDir() {
		return "", linkFailure("source-not-directory", "caminho source não é diretório", abs, "informe um diretório de repositório Git local")
	}
	return canonical(abs), nil
}

func validLinkRepository(inspect LinkGitInspect, path string) (LinkRepositoryFacts, error) {
	facts, err := inspect(path)
	if err != nil {
		return LinkRepositoryFacts{}, linkFailure("source-not-git", "caminho source não é um repositório Git válido", path, "informe a raiz de um repositório Git local")
	}
	if facts.IsBare {
		return LinkRepositoryFacts{}, linkFailure("source-bare", "repositório source bare não é aceito", path, "informe um repositório Git com árvore de trabalho")
	}
	if !facts.HasWorktree || facts.WorktreeRoot == "" {
		return LinkRepositoryFacts{}, linkFailure("source-no-worktree", "repositório source sem árvore de trabalho", path, "informe um repositório Git não-bare")
	}
	if !samePath(facts.WorktreeRoot, path) {
		return LinkRepositoryFacts{}, linkFailure("source-not-git-root", "caminho source não é raiz Git própria", path, "informe a raiz do repositório Git")
	}
	return facts, nil
}

// namedFacts é um repositório já associado ao workspace, com os fatos Git necessários para
// comparar identidade e sobreposição contra um candidato.
type namedFacts struct {
	Name  string
	Path  string
	Facts LinkRepositoryFacts
}

// validateRepositorySeparation verifica o candidato contra todos os repositórios já associados ao
// workspace — knowledge, source e cada adicional registrado. Como o conjunto é válido antes de
// cada operação, comparar apenas o candidato contra cada membro preserva o invariante.
//
// Dois repositórios que compartilham CommonDir compartilham histórico e NÃO são independentes,
// ainda que suas árvores de trabalho sejam distintas: é o caso de um Git worktree de um
// repositório já registrado, recusado por decisão registrada na especificação (FR-013, FR-014).
func validateRepositorySeparation(candidate string, candidateFacts LinkRepositoryFacts, existing []namedFacts) error {
	for _, other := range existing {
		if samePath(other.Facts.WorktreeRoot, candidateFacts.WorktreeRoot) ||
			samePath(other.Facts.CommonDir, candidateFacts.CommonDir) {
			return linkFailure("repositories-not-independent", "é o mesmo repositório que "+other.Name, candidate, "informe um repositório com histórico Git próprio")
		}
		if containsPath(other.Path, candidate) || containsPath(candidate, other.Path) ||
			containsPath(other.Facts.WorktreeRoot, candidateFacts.WorktreeRoot) ||
			containsPath(candidateFacts.WorktreeRoot, other.Facts.WorktreeRoot) {
			return linkFailure("repositories-overlap", "sobreposição perigosa com "+other.Name, candidate, "mantenha os repositórios em diretórios separados")
		}
	}
	return nil
}

// workspaceNamedFacts coleta os fatos Git de knowledge e dos repositórios registrados, pulando
// entradas que não podem ser inspecionadas: uma entrada quebrada não impede validar o candidato.
func workspaceNamedFacts(inspect LinkGitInspect, root, knowledge string, knowledgeFacts LinkRepositoryFacts, data manifest, skipName string) []namedFacts {
	existing := []namedFacts{{Name: "knowledge", Path: knowledge, Facts: knowledgeFacts}}
	for _, entry := range data.Repositories {
		if strings.EqualFold(entry.Name, skipName) {
			continue
		}
		path, err := repositoryPath(root, entry)
		if err != nil {
			continue
		}
		facts, err := inspect(path)
		if err != nil || !facts.HasWorktree || facts.IsBare {
			continue
		}
		existing = append(existing, namedFacts{Name: entry.Name, Path: canonical(path), Facts: facts})
	}
	return existing
}

func linkSameSource(inspect LinkGitInspect, previous, candidate string) bool {
	if samePath(previous, candidate) {
		return true
	}
	previousFacts, err := inspect(previous)
	if err != nil || previousFacts.IsBare || !previousFacts.HasWorktree {
		return false
	}
	candidateFacts, err := inspect(candidate)
	if err != nil || candidateFacts.IsBare || !candidateFacts.HasWorktree {
		return false
	}
	return samePath(previousFacts.WorktreeRoot, candidateFacts.WorktreeRoot) &&
		samePath(previousFacts.CommonDir, candidateFacts.CommonDir)
}

var errManifestChanged = errors.New("manifesto alterado durante a preparação")

func writeManifestAtomically(path string, content []byte, expected ...[]byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".cerne-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(info.Mode().Perm()); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(content); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if len(expected) != 0 {
		current, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(current, expected[0]) {
			return errManifestChanged
		}
	}
	return replaceManifestFile(tempPath, path)
}

func linkFailure(code, cause, path, correction string) LinkFailure {
	if path != "" {
		path = filepath.Clean(path)
	}
	return LinkFailure{Code: code, Cause: cause, Path: path, Correction: correction}
}

// validateLinkSeparation é o caso de dois repositórios do invariante generalizado, usado por init e
// restore, onde o workspace ainda não tem repositórios adicionais registrados.
func validateLinkSeparation(knowledge, source string, knowledgeFacts, sourceFacts LinkRepositoryFacts) error {
	return validateRepositorySeparation(source, sourceFacts, []namedFacts{
		{Name: "knowledge", Path: knowledge, Facts: knowledgeFacts},
	})
}
