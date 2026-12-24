package workspace

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/localization"
)

var (
	ErrInvalidName       = errors.New("nome de projeto inválido")
	ErrUnsafeDestination = errors.New("destino inseguro")
)

//go:embed knowledge-readme.md
var knowledgeReadme string

//go:embed knowledge-readme.pt-BR.md
var knowledgeReadmePTBR string

var openKnowledgeReadme = os.OpenFile

type Result struct {
	Name          string
	KnowledgePath string
	// RepositoryName e RepositoryPath descrevem o repositório de código criado com --source ou
	// --clone; ficam vazios sem eles.
	RepositoryName    string
	RepositoryPath    string
	SourceMode        SourceMode
	Origin            OriginOutcome
	AuditPath         string
	rootIdentity      ownedPath
	knowledgeIdentity ownedPath
}

type SourceMode string

const (
	SourceEmpty SourceMode = "empty"
	SourceLocal SourceMode = "local"
	SourceClone SourceMode = "clone"
)

type SourceInitRequest struct {
	Mode              SourceMode
	Input             string
	OriginTransport   string
	OriginFingerprint string
	ReadOrigin        ReadOrigin
	ValidateOrigin    ValidateOrigin
}

type CloneSource func(string, string) error

type SourceInitFailure struct {
	Code       string
	Cause      string
	Correction string
	Incomplete bool
}

func (failure SourceInitFailure) Error() string { return failure.Cause }

func Init(parent, name string, initRepository func(string) error) (result Result, err error) {
	return InitInLanguage(parent, name, localization.English, initRepository)
}

func InitInLanguage(parent, name string, language localization.Language, initRepository func(string) error) (result Result, err error) {
	return initWorkspace(parent, name, WorkflowDefinition{}, language, initRepository)
}

func InitWithSource(parent, name string, request SourceInitRequest, initRepository func(string) error, inspect LinkGitInspect, clone CloneSource) (Result, error) {
	result, _, err := InitWithSourceAndWorkflow(parent, name, request, WorkflowDefinition{}, initRepository, inspect, clone)
	return result, err
}

func InitWithSourceAndWorkflow(parent, name string, request SourceInitRequest, definition WorkflowDefinition, initRepository func(string) error, inspect LinkGitInspect, clone CloneSource) (Result, WorkflowResult, error) {
	return InitWithSourceAndWorkflowAndRuntime(parent, name, request, definition, "", initRepository, inspect, clone)
}

func InitWithSourceAndWorkflowAndRuntime(parent, name string, request SourceInitRequest, definition WorkflowDefinition, agent string, initRepository func(string) error, inspect LinkGitInspect, clone CloneSource) (Result, WorkflowResult, error) {
	return InitWithSourceAndWorkflowAndRuntimeInLanguage(parent, name, request, definition, agent, localization.English, initRepository, inspect, clone)
}

func InitWithSourceAndWorkflowAndRuntimeInLanguage(parent, name string, request SourceInitRequest, definition WorkflowDefinition, agent string, language localization.Language, initRepository func(string) error, inspect LinkGitInspect, clone CloneSource) (Result, WorkflowResult, error) {
	if definition.Provider != "" {
		if _, _, err := workflowPaths(filepath.Join(parent, name, "knowledge"), definition); err != nil {
			return Result{}, WorkflowResult{}, errors.New("workflow inválido")
		}
	}
	result, err := initWithSource(parent, name, request, definition, language, initRepository, inspect, clone)
	if err != nil || definition.Provider == "" {
		return result, WorkflowResult{}, err
	}
	authorization := "--workflow"
	if agent != "" {
		authorization += " --agent " + agent
	}
	workflow, err := applyWorkflow(result.KnowledgePath, definition, "init", authorization, agent)
	workflow.ProjectName = name
	return result, workflow, err
}

func initWithSource(parent, name string, request SourceInitRequest, definition WorkflowDefinition, language localization.Language, initRepository func(string) error, inspect LinkGitInspect, clone CloneSource) (Result, error) {
	switch request.Mode {
	case SourceLocal:
		return initWithLocalSource(parent, name, request, definition, language, initRepository, inspect)
	case SourceClone:
		return initWithClonedSource(parent, name, request, definition, language, initRepository, inspect, clone)
	default:
		return Result{}, errors.New("modo de source inválido")
	}
}

func InitWithWorkflow(parent, name string, definition WorkflowDefinition, initRepository func(string) error) (Result, WorkflowResult, error) {
	return InitWithWorkflowAndRuntime(parent, name, definition, "", initRepository)
}

func InitWithWorkflowAndRuntime(parent, name string, definition WorkflowDefinition, agent string, initRepository func(string) error) (Result, WorkflowResult, error) {
	return InitWithWorkflowAndRuntimeInLanguage(parent, name, definition, agent, localization.English, initRepository)
}

func InitWithWorkflowAndRuntimeInLanguage(parent, name string, definition WorkflowDefinition, agent string, language localization.Language, initRepository func(string) error) (Result, WorkflowResult, error) {
	if definition.Provider == "" {
		return Result{}, WorkflowResult{}, errors.New("workflow inválido")
	}
	if _, _, err := workflowPaths(filepath.Join(parent, name, "knowledge"), definition); err != nil {
		return Result{}, WorkflowResult{}, errors.New("workflow inválido")
	}
	result, err := initWorkspace(parent, name, definition, language, initRepository)
	if err != nil {
		return Result{}, WorkflowResult{}, err
	}
	authorization := "--workflow"
	if agent != "" {
		authorization += " --agent " + agent
	}
	workflow, err := applyWorkflow(result.KnowledgePath, definition, "init", authorization, agent)
	workflow.ProjectName = name
	return result, workflow, err
}

func initWorkspace(parent, name string, definition WorkflowDefinition, language localization.Language, initRepository func(string) error) (result Result, err error) {
	return initWorkspaceMode(parent, name, definition, language, nil, initRepository)
}

// initWorkspaceMode cria a raiz e o knowledge, com o manifesto 3 listando repositories.
func initWorkspaceMode(parent, name string, definition WorkflowDefinition, language localization.Language, repositories []RepositoryEntry, initRepository func(string) error) (result Result, err error) {
	if err := ValidateName(name); err != nil {
		return Result{}, err
	}

	root, err := filepath.Abs(filepath.Join(parent, name))
	if err != nil {
		return Result{}, fmt.Errorf("não foi possível resolver o destino: %w", err)
	}

	var created []ownedPath
	defer func() {
		if err == nil {
			return
		}
		if rollbackErr := removeCreated(created); rollbackErr != nil {
			err = fmt.Errorf("%w; falha no rollback: %v", err, rollbackErr)
		}
	}()

	var rootIdentity ownedPath
	if info, err := os.Lstat(root); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return Result{}, fmt.Errorf("%w: %q não é um diretório regular", ErrUnsafeDestination, root)
		}
		rootIdentity = ownedPath{path: filepath.Clean(root), info: info}
		empty, err := isEmpty(root)
		if err != nil {
			return Result{}, fmt.Errorf("não foi possível inspecionar o destino %q: %w", root, err)
		}
		if !empty {
			return Result{}, fmt.Errorf("%w: %q não está vazio", ErrUnsafeDestination, root)
		}
	} else if os.IsNotExist(err) {
		if err := os.Mkdir(root, 0o755); err != nil {
			return Result{}, fmt.Errorf("não foi possível criar o destino %q: %w", root, err)
		}
		owned, err := recordOwnedPath(root)
		if err != nil {
			return Result{}, fmt.Errorf("não foi possível confirmar ownership de %q: %w", root, err)
		}
		rootIdentity = owned
		created = append(created, owned)
	} else {
		return Result{}, fmt.Errorf("não foi possível inspecionar o destino %q: %w", root, err)
	}

	knowledge := filepath.Join(root, "knowledge")
	knowledgeDirs := commonKnowledgeDirectories(knowledge)
	if definition.Provider == "" || filepath.Clean(filepath.FromSlash(definition.CanonicalSpecs)) == "specs" {
		knowledgeDirs = append(knowledgeDirs, filepath.Join(knowledge, "specs"))
	}
	directories := append([]string{knowledge}, knowledgeDirs...)
	for _, directory := range directories {
		if err := os.Mkdir(directory, 0o755); err != nil {
			return Result{}, fmt.Errorf("não foi possível criar %q: %w", directory, err)
		}
		owned, err := recordOwnedPath(directory)
		if err != nil {
			return Result{}, fmt.Errorf("não foi possível confirmar ownership de %q: %w", directory, err)
		}
		created = append(created, owned)
	}
	for _, directory := range knowledgeDirs {
		if err := os.WriteFile(filepath.Join(directory, ".gitkeep"), nil, 0o644); err != nil {
			return Result{}, fmt.Errorf("não foi possível preservar %q no Git: %w", directory, err)
		}
	}

	manifestPath := filepath.Join(knowledge, "cerne.json")
	manifestFile, err := os.OpenFile(manifestPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return Result{}, fmt.Errorf("não foi possível criar o manifesto: %w", err)
	}
	ownedManifest, err := recordOwnedPath(manifestPath)
	if err != nil {
		manifestFile.Close()
		return Result{}, fmt.Errorf("não foi possível confirmar ownership de %q: %w", manifestPath, err)
	}
	created = append(created, ownedManifest)
	data := manifest{Name: name, Repositories: repositories}
	if definition.Provider != "" {
		data.WorkflowDeclared, data.WorkflowProvider = true, definition.Provider
	}
	content, encodeErr := encodeManifest(data)
	if encodeErr != nil {
		manifestFile.Close()
		return Result{}, fmt.Errorf("não foi possível gravar o manifesto: %w", encodeErr)
	}
	_, writeErr := manifestFile.Write(content)
	closeErr := manifestFile.Close()
	if writeErr != nil {
		return Result{}, fmt.Errorf("não foi possível gravar o manifesto: %w", writeErr)
	}
	if closeErr != nil {
		return Result{}, fmt.Errorf("não foi possível concluir o manifesto: %w", closeErr)
	}

	readmePath := filepath.Join(knowledge, "README.md")
	readme, err := openKnowledgeReadme(readmePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return Result{}, fmt.Errorf("não foi possível criar o README do knowledge: %w", err)
	}
	template := knowledgeReadme
	if language == localization.PortugueseBrazil {
		template = knowledgeReadmePTBR
	}
	template = strings.ReplaceAll(template, "\r\n", "\n")
	_, writeErr = io.WriteString(readme, strings.ReplaceAll(template, "{{PROJECT_NAME}}", name))
	closeErr = readme.Close()
	if writeErr != nil {
		return Result{}, fmt.Errorf("não foi possível gravar o README do knowledge: %w", writeErr)
	}
	if closeErr != nil {
		return Result{}, fmt.Errorf("não foi possível concluir o README do knowledge: %w", closeErr)
	}

	if err := initRepository(knowledge); err != nil {
		return Result{}, err
	}

	knowledgeIdentity, err := recordOwnedPath(knowledge)
	if err != nil {
		return Result{}, fmt.Errorf("não foi possível confirmar ownership de %q: %w", knowledge, err)
	}
	return Result{
		Name: name, KnowledgePath: knowledge, SourceMode: SourceEmpty,
		rootIdentity: rootIdentity, knowledgeIdentity: knowledgeIdentity,
	}, nil
}

func initWithLocalSource(parent, name string, request SourceInitRequest, definition WorkflowDefinition, language localization.Language, initRepository func(string) error, inspect LinkGitInspect) (Result, error) {
	input := request.Input
	if inspect == nil {
		return Result{}, sourceInitFailure("git-unavailable", "Git indisponível", "instale o Git e disponibilize-o no PATH", false)
	}
	candidate, err := resolveLinkPath(parent, input)
	if err != nil {
		return Result{}, err
	}
	before, err := validLinkRepository(inspect, candidate)
	if err != nil {
		return Result{}, err
	}
	root := filepath.Join(canonical(parent), name)
	if samePath(candidate, root) || containsPath(root, candidate) || containsPath(candidate, root) {
		return Result{}, linkFailure("repositories-overlap", "sobreposição perigosa entre o workspace e o repositório", candidate, "mantenha os repositórios em diretórios separados")
	}
	entry := RepositoryEntry{Name: filepath.Base(candidate), Path: manifestPathFor(root, candidate)}
	if err := linkNameFailure(entry.Name, nil, -1); err != nil {
		return Result{}, err
	}
	origin, outcome := recordedOrigin(candidate, request.ReadOrigin, request.ValidateOrigin)
	entry.Origin = origin
	rootExisted := pathExists(root)
	result, err := initWorkspaceMode(parent, name, definition, language, []RepositoryEntry{entry}, initRepository)
	if err != nil {
		return Result{}, err
	}
	rollback := func(failure error) (Result, error) {
		if rollbackErr := rollbackInitializedWorkspace(result, rootExisted); rollbackErr != nil {
			failure = fmt.Errorf("%w; falha no rollback: %v", failure, rollbackErr)
		}
		return Result{}, failure
	}
	after, err := validLinkRepository(inspect, candidate)
	if err != nil || !sameRepositoryFacts(before, after) {
		return rollback(sourceInitFailure("source-changed", "source local mudou durante a inicialização", "verifique o repositório e tente novamente", false))
	}
	knowledgeFacts, err := validLinkRepository(inspect, result.KnowledgePath)
	if err != nil {
		return rollback(sourceInitFailure("knowledge-invalid", "repositório knowledge inválido", "verifique o Git e tente novamente", false))
	}
	if err := validateLinkSeparation(result.KnowledgePath, candidate, knowledgeFacts, after); err != nil {
		return rollback(err)
	}
	result.RepositoryName, result.RepositoryPath = entry.Name, candidate
	result.SourceMode, result.Origin = SourceLocal, outcome
	return result, nil
}

func sameRepositoryFacts(left, right LinkRepositoryFacts) bool {
	return left.HasWorktree == right.HasWorktree && left.IsBare == right.IsBare &&
		samePath(left.WorktreeRoot, right.WorktreeRoot) && samePath(left.CommonDir, right.CommonDir)
}

func initWithClonedSource(parent, name string, request SourceInitRequest, definition WorkflowDefinition, language localization.Language, initRepository func(string) error, inspect LinkGitInspect, clone CloneSource) (Result, error) {
	if inspect == nil || clone == nil || request.Input == "" || request.OriginTransport == "" || request.OriginFingerprint == "" {
		return Result{}, sourceInitFailure("source-clone-unavailable", "clone do source indisponível", "instale o Git e tente novamente", false)
	}
	repositoryName := RepositoryNameFromOrigin(request.Input)
	if err := linkNameFailure(repositoryName, nil, -1); err != nil {
		return Result{}, err
	}
	entry := RepositoryEntry{Name: repositoryName}
	outcome := OriginUnchecked
	if request.ValidateOrigin != nil {
		// git clone grava a entrada como remote.origin.url, então a origem é a própria entrada.
		outcome = OriginNone
		if request.ValidateOrigin(request.Input) == nil {
			entry.Origin, outcome = request.Input, OriginRecorded
		}
	}
	root := filepath.Join(canonical(parent), name)
	rootExisted := pathExists(root)
	result, err := initWorkspaceMode(parent, name, definition, language, []RepositoryEntry{entry}, initRepository)
	if err != nil {
		return Result{}, err
	}
	result.SourceMode, result.Origin = SourceClone, outcome
	result.RepositoryName, result.RepositoryPath = repositoryName, filepath.Join(root, repositoryName)
	auditPath, attempt, err := startCloneAudit(result.KnowledgePath, name, repositoryName, request)
	if err != nil {
		if rollbackErr := rollbackInitializedWorkspace(result, rootExisted); rollbackErr != nil {
			err = fmt.Errorf("%w; falha no rollback: %v", err, rollbackErr)
		}
		return Result{}, sourceInitFailure("source-clone-audit-failed", "não foi possível registrar a tentativa de clone", "verifique as permissões de knowledge/runs", false)
	}
	result.AuditPath = auditPath
	staging, err := os.MkdirTemp(root, ".source-clone-")
	if err != nil {
		_ = finishCloneAudit(auditPath, attempt, "failed", "staging-failed")
		return result, incompleteCloneFailure()
	}
	if err := os.Chmod(staging, 0o700); err != nil {
		_ = cleanupCloneStaging(root, staging)
		_ = finishCloneAudit(auditPath, attempt, "failed", "staging-failed")
		return result, incompleteCloneFailure()
	}
	fail := func(category string) (Result, error) {
		if err := cleanupCloneStaging(root, staging); err != nil {
			category = "cleanup-failed"
		}
		if err := finishCloneAudit(auditPath, attempt, "failed", category); err != nil {
			return result, incompleteCloneFailure()
		}
		return result, incompleteCloneFailure()
	}
	if err := clone(request.Input, staging); err != nil {
		return fail("clone-failed")
	}
	cloneFacts, err := validLinkRepository(inspect, staging)
	if err != nil {
		return fail("invalid-result")
	}
	knowledgeFacts, err := validLinkRepository(inspect, result.KnowledgePath)
	if err != nil || validateLinkSeparation(result.KnowledgePath, staging, knowledgeFacts, cloneFacts) != nil {
		return fail("invalid-result")
	}
	if err := promoteDirectoryNoReplace(staging, result.RepositoryPath); err != nil {
		return fail("promotion-failed")
	}
	staging = ""
	if err := finishCloneAudit(auditPath, attempt, "succeeded", ""); err != nil {
		return result, incompleteCloneFailure()
	}
	return result, nil
}

type cloneAttempt struct {
	Kind              string `json:"kind"`
	Executor          string `json:"executor"`
	Operation         string `json:"operation"`
	Project           string `json:"project"`
	Destination       string `json:"destination"`
	OriginTransport   string `json:"origin_transport"`
	OriginFingerprint string `json:"origin_fingerprint"`
	Authorization     string `json:"authorization"`
	Status            string `json:"status"`
	StartedAt         string `json:"started_at"`
	FinishedAt        string `json:"finished_at,omitempty"`
	Failure           string `json:"failure,omitempty"`
}

var openCloneAudit = os.OpenFile
var removeCloneStaging = os.RemoveAll

func startCloneAudit(knowledge, project, repository string, request SourceInitRequest) (string, cloneAttempt, error) {
	attempt := cloneAttempt{
		Kind: "source-clone", Executor: "git", Operation: "clone", Project: project,
		Destination: repository, OriginTransport: request.OriginTransport,
		OriginFingerprint: request.OriginFingerprint, Authorization: "--clone",
		Status: "started", StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	path := filepath.Join(knowledge, "runs", "source-clone.json")
	file, err := openCloneAudit(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", attempt, err
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(attempt); err != nil {
		file.Close()
		os.Remove(path)
		return "", attempt, err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		os.Remove(path)
		return "", attempt, err
	}
	if err := file.Close(); err != nil {
		os.Remove(path)
		return "", attempt, err
	}
	return path, attempt, nil
}

func finishCloneAudit(path string, attempt cloneAttempt, status, failure string) error {
	attempt.Status = status
	attempt.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
	attempt.Failure = failure
	content, err := json.MarshalIndent(attempt, "", "  ")
	if err != nil {
		return err
	}
	return writeManifestAtomically(path, append(content, '\n'))
}

func cleanupCloneStaging(root, staging string) error {
	if staging == "" || filepath.Dir(filepath.Clean(staging)) != filepath.Clean(root) ||
		!strings.HasPrefix(filepath.Base(staging), ".source-clone-") {
		return errors.New("ownership do staging não confirmada")
	}
	info, err := os.Lstat(staging)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("ownership do staging não confirmada")
	}
	return removeCloneStaging(staging)
}

func rollbackInitializedWorkspace(result Result, rootExisted bool) error {
	if !rootExisted {
		return removeOwnedPath(result.rootIdentity)
	}
	return removeOwnedPath(result.knowledgeIdentity)
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func sourceInitFailure(code, cause, correction string, incomplete bool) SourceInitFailure {
	return SourceInitFailure{Code: code, Cause: cause, Correction: correction, Incomplete: incomplete}
}

func incompleteCloneFailure() SourceInitFailure {
	return sourceInitFailure("source-clone-incomplete", "não foi possível concluir o clone do source", "inspecione knowledge/runs/source-clone.json e vincule o repositório com cerne link ou remova o workspace incompleto antes de repetir o init", true)
}

// RepositoryNameFromOrigin deriva o nome de um repositório clonado: o último segmento da origem, sem
// .git. Aceita URLs, a forma scp (git@host:org/repo.git) e caminhos locais.
func RepositoryNameFromOrigin(origin string) string {
	trimmed := strings.TrimRight(strings.ReplaceAll(origin, `\`, "/"), "/")
	if index := strings.LastIndexAny(trimmed, "/:"); index >= 0 {
		trimmed = trimmed[index+1:]
	}
	return strings.TrimSuffix(trimmed, ".git")
}

func ValidateName(name string) error {
	if len(name) == 0 || len(name) > 255 || !asciiAlphaNumeric(name[0]) {
		return fmt.Errorf("%w: use de 1 a 255 caracteres ASCII e comece por letra ou número",
			ErrInvalidName)
	}
	for index := 1; index < len(name); index++ {
		character := name[index]
		if !asciiAlphaNumeric(character) && character != '.' && character != '_' && character != '-' {
			return fmt.Errorf("%w: use somente letras ASCII, números, ponto, hífen ou sublinhado",
				ErrInvalidName)
		}
	}
	if name[len(name)-1] == '.' {
		return fmt.Errorf("%w: o nome não pode terminar em ponto", ErrInvalidName)
	}
	stem := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" ||
		len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) &&
			stem[3] >= '1' && stem[3] <= '9' {
		return fmt.Errorf("%w: %q é reservado nos sistemas suportados", ErrInvalidName, name)
	}
	return nil
}

func asciiAlphaNumeric(character byte) bool {
	return character >= 'a' && character <= 'z' ||
		character >= 'A' && character <= 'Z' ||
		character >= '0' && character <= '9'
}

type ownedPath struct {
	path string
	info os.FileInfo
}

func recordOwnedPath(path string) (ownedPath, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return ownedPath{}, err
	}
	return ownedPath{path: filepath.Clean(path), info: info}, nil
}

func removeCreated(paths []ownedPath) error {
	var rollbackErr error
	for index := len(paths) - 1; index >= 0; index-- {
		if err := removeOwnedPath(paths[index]); err != nil {
			rollbackErr = errors.Join(rollbackErr, fmt.Errorf("remover %q: %w", paths[index].path, err))
		}
	}
	return rollbackErr
}

func removeOwnedPath(path ownedPath) error {
	if path.path == "" || path.info == nil {
		return errors.New("ownership do rollback não confirmada")
	}
	info, err := os.Lstat(path.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || info.Mode().Type() != path.info.Mode().Type() || !os.SameFile(info, path.info) {
		return errors.New("ownership do rollback não confirmada")
	}
	return os.RemoveAll(path.path)
}

func knowledgeDirectories(root string) []string {
	names := []string{"product", "specs", "decisions", "policies", "runs"}
	return namedDirectories(root, names)
}

func commonKnowledgeDirectories(root string) []string {
	return namedDirectories(root, []string{"product", "decisions", "policies", "runs"})
}

func namedDirectories(root string, names []string) []string {
	directories := make([]string, len(names))
	for index, name := range names {
		directories[index] = filepath.Join(root, name)
	}
	return directories
}

func isEmpty(directory string) (bool, error) {
	handle, err := os.Open(directory)
	if err != nil {
		return false, err
	}
	defer handle.Close()
	_, err = handle.Readdirnames(1)
	if err == io.EOF {
		return true, nil
	}
	return false, err
}
