package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// RestoreRequest pede a restauração de um workspace a partir do knowledge. Os repositórios com
// origem e sem path são clonados em <raiz>/<name> depois da autorização do plano.
type RestoreRequest struct {
	KnowledgeOrigin string
	Declared        *DeclaredOrigins
}

type RestoreResult struct {
	Name          string
	KnowledgePath string
	AuditPath     string
	Repositories  []RestoredRepository
	// Missing lista os repositórios registrados que não estão no disco depois da restauração: sem
	// origem, ou com path para fora do workspace.
	Missing []RepositoryEntry
}

type RestoreFailure struct {
	Code       string
	Cause      string
	Correction string
	// Repository nomeia o repositório afetado quando a falha é específica de um deles.
	Repository string
}

func (failure RestoreFailure) Error() string { return failure.Cause }

type restorePhase struct {
	Operation  string `json:"operation"`
	Status     string `json:"status"`
	StartedAt  string `json:"started_at,omitempty"`
	FinishedAt string `json:"finished_at,omitempty"`
	Failure    string `json:"failure,omitempty"`
}

type restoreAttempt struct {
	Kind          string        `json:"kind"`
	Executor      string        `json:"executor"`
	Operation     string        `json:"operation"`
	Authorization string        `json:"authorization"`
	WorkspaceName string        `json:"workspace_name,omitempty"`
	Status        string        `json:"status"`
	StartedAt     string        `json:"started_at"`
	FinishedAt    string        `json:"finished_at,omitempty"`
	Phases        restorePhases `json:"phases"`
}

type restorePhases struct {
	Knowledge restorePhase `json:"knowledge"`
	// Repositories registra cada repositório clonado, sem sua origem.
	Repositories []restoreRepositoryPhase `json:"repositories,omitempty"`
}

type restoreRepositoryPhase struct {
	Name string `json:"name"`
	restorePhase
}

var replaceRestoreAudit = atomicReplaceFile

func Restore(parent, home string, request RestoreRequest, inspect LinkGitInspect, clone CloneSource, resolve WorkflowResolver) (result RestoreResult, err error) {
	parent = canonical(parent)
	if request.KnowledgeOrigin == "" || !request.Declared.ready() || clone == nil || inspect == nil {
		return result, restoreFailure("restore-unavailable", "restauração indisponível", "instale o Git e informe a origem do knowledge")
	}
	if err := regularDir(parent); err != nil {
		return result, restoreFailure("destination-invalid", "destino da restauração é inválido", "execute o comando em um diretório regular e acessível")
	}

	audit, attempt, err := startRestoreAudit(home, request.Declared)
	if err != nil {
		return result, restoreFailure("audit-start-failed", "não foi possível registrar a tentativa de restauração", "verifique a segurança e as permissões de ~/.cerne/audit")
	}
	result.AuditPath = audit.path
	defer audit.root.Close()
	staging := ""
	var stagingInfo os.FileInfo
	finalRoot := ""
	fail := func(category, cause, correction string) (RestoreResult, error) {
		auditWritable := category != "audit-failed" && category != "audit-finalization-failed"
		cleanupFailed := false
		// Enquanto não há promoção, o único artefato da tentativa é o staging; finalRoot só passa a
		// pertencer a ela depois de staging ser esvaziado.
		target, owner, prefix := staging, parent, ".cerne-restore-"
		if target == "" && finalRoot != "" {
			target, owner, prefix = finalRoot, filepath.Dir(finalRoot), filepath.Base(finalRoot)
		}
		if target != "" && stagingInfo != nil && cleanupOwnedRestore(target, owner, prefix, stagingInfo) != nil {
			category = "cleanup-failed"
			cleanupFailed = true
		}
		attempt.Status = "failed"
		attempt.FinishedAt = restoreTimestamp()
		finishRestorePhases(&attempt, category)
		if auditWritable {
			_ = audit.write(attempt)
		}
		if cleanupFailed {
			cause = "restauração falhou e a limpeza não pôde ser confirmada"
			correction = "preserve o alvo concorrente e inspecione ~/.cerne/audit antes de agir manualmente"
		}
		return result, restoreFailure(category, cause, correction)
	}

	staging, err = os.MkdirTemp(parent, ".cerne-restore-")
	if err != nil {
		return fail("staging-failed", "não foi possível preparar a restauração", "verifique as permissões do diretório atual")
	}
	stagingInfo, err = restorePathIdentity(staging)
	if err != nil {
		return fail("staging-failed", "não foi possível confirmar a restauração", "verifique o sistema de arquivos")
	}
	if err := os.Chmod(staging, 0o700); err != nil {
		return fail("staging-failed", "não foi possível proteger a restauração", "verifique as permissões do diretório atual")
	}

	knowledge := filepath.Join(staging, "knowledge")
	startRestorePhase(&attempt.Phases.Knowledge, "clone")
	if err := audit.write(attempt); err != nil {
		return fail("audit-failed", "não foi possível atualizar a auditoria", "verifique ~/.cerne/audit")
	}
	if err := clone(request.KnowledgeOrigin, knowledge); err != nil {
		attempt.Phases.Knowledge.Failure = "clone-failed"
		return fail("knowledge-clone-failed", "não foi possível clonar knowledge", "verifique acesso à origem e tente novamente")
	}
	manifestPath := filepath.Join(knowledge, "cerne.json")
	data, err := validateRestoreKnowledge(knowledge, manifestPath, inspect, resolve)
	if errors.Is(err, errManifestOutdated) {
		attempt.Phases.Knowledge.Failure = "manifest-outdated"
		return fail("manifest-outdated", "knowledge usa o formato anterior do manifesto", manifestOutdatedCorrection+"; faça commit e push e restaure novamente")
	}
	if err != nil {
		attempt.Phases.Knowledge.Failure = "invalid-result"
		return fail("knowledge-invalid", "knowledge restaurado é inválido", "corrija o repositório de knowledge e tente novamente")
	}
	attempt.WorkspaceName = data.Name
	finishRestorePhase(&attempt.Phases.Knowledge)

	finalRoot = filepath.Join(parent, data.Name)
	if _, err := os.Lstat(finalRoot); !errors.Is(err, os.ErrNotExist) {
		return fail("destination-exists", "destino do workspace já existe", "escolha outro diretório ou remova manualmente o destino existente")
	}
	finalKnowledge := filepath.Join(finalRoot, "knowledge")

	clones, err := planDeclaredClones(data, request.Declared)
	if err != nil {
		var failure RestoreFailure
		errors.As(err, &failure)
		failed, err := fail(failure.Code, failure.Cause, failure.Correction)
		return failed, withRepository(err, failure.Repository)
	}
	if len(clones) > 0 {
		if !request.Declared.Authorize(RestorePlan{WorkspaceName: data.Name, Clones: clones}) {
			attempt.Authorization = "declined"
			return fail("restore-declined", "restauração não autorizada", "execute novamente e confirme o plano")
		}
		if !request.Declared.Preauthorized {
			attempt.Authorization = "interactive-confirmation"
		}
	}
	for _, planned := range clones {
		attempt.Phases.Repositories = append(attempt.Phases.Repositories, restoreRepositoryPhase{
			Name: planned.Name, restorePhase: restorePhase{Operation: "clone", Status: "pending"},
		})
	}

	for index, planned := range clones {
		phase := &attempt.Phases.Repositories[index].restorePhase
		failRepository := func(category, cause, correction string) (RestoreResult, error) {
			failed, err := fail(category, cause, correction)
			return failed, withRepository(err, planned.Name)
		}
		startRestorePhase(phase, "clone")
		if err := audit.write(attempt); err != nil {
			return fail("audit-failed", "não foi possível atualizar a auditoria", "verifique ~/.cerne/audit")
		}
		destination := stagedPath(staging, planned.Destination)
		if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
			return failRepository("restore-destinations-conflict", "a pasta de destino já existe no knowledge restaurado", "remova o artefato do repositório knowledge")
		}
		if err := clone(planned.Origin, destination); err != nil {
			phase.Failure = "clone-failed"
			return failRepository("repository-clone-failed", "não foi possível clonar o repositório", "verifique o acesso à origem declarada e tente novamente")
		}
		if _, err := validLinkRepository(inspect, destination); err != nil {
			return failRepository("repository-invalid", "repositório restaurado é inválido", "verifique o repositório de origem e tente novamente")
		}
		finishRestorePhase(phase)
		result.Repositories = append(result.Repositories, RestoredRepository{Name: planned.Name, Path: stagedPath(finalRoot, planned.Destination)})
	}
	stagedRepositories := make([]RestoredRepository, 0, len(result.Repositories))
	for _, repository := range result.Repositories {
		stagedRepositories = append(stagedRepositories, RestoredRepository{Name: repository.Name, Path: stagedPath(staging, repository.Name)})
	}
	if validateRestoredSet(inspect, knowledge, stagedRepositories) != nil {
		return fail("repository-invalid", "repositórios restaurados não são independentes", "use repositórios Git independentes")
	}

	if err := promoteDirectoryNoReplace(staging, finalRoot); err != nil {
		finalRoot = ""
		return fail("promotion-failed", "não foi possível promover o workspace", "verifique se o destino foi criado concorrentemente")
	}
	staging = ""
	result.Name, result.KnowledgePath = data.Name, finalKnowledge
	if _, err := os.Lstat(filepath.Join(finalRoot, ".git")); !errors.Is(err, os.ErrNotExist) {
		return fail("post-validation-failed", "workspace promovido falhou na validação", "inspecione o sistema de arquivos e tente novamente")
	}
	finalManifest, err := validateRestoreKnowledge(finalKnowledge, filepath.Join(finalKnowledge, "cerne.json"), inspect, resolve)
	if err != nil || validateRestoredSet(inspect, finalKnowledge, result.Repositories) != nil {
		return fail("post-validation-failed", "workspace promovido falhou na validação", "inspecione o sistema de arquivos e tente novamente")
	}
	result.Missing = missingRepositories(finalRoot, finalManifest)
	attempt.Status, attempt.FinishedAt = "succeeded", restoreTimestamp()
	if err := audit.write(attempt); err != nil {
		return fail("audit-finalization-failed", "não foi possível finalizar a auditoria", "verifique ~/.cerne/audit antes de tentar novamente")
	}
	finalRoot = ""
	return result, nil
}

func validateRestoreKnowledge(knowledge, manifestPath string, inspect LinkGitInspect, resolve WorkflowResolver) (manifest, error) {
	info, err := os.Lstat(manifestPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return manifest{}, errors.New("manifesto irregular")
	}
	data, err := readManifest(manifestPath)
	if errors.Is(err, errManifestOutdated) {
		return manifest{}, err
	}
	if err != nil || data.VersionErr != nil || data.WorkflowErr != nil {
		return manifest{}, errors.New("manifesto inválido")
	}
	if _, err := validLinkRepository(inspect, knowledge); err != nil {
		return manifest{}, err
	}
	directories := commonKnowledgeDirectories(knowledge)
	if !data.WorkflowDeclared {
		directories = append(directories, filepath.Join(knowledge, "specs"))
	}
	for _, directory := range directories {
		if regularDir(directory) != nil || noSymlink(directory) != nil {
			return manifest{}, errors.New("diretório obrigatório ausente")
		}
	}
	if data.WorkflowDeclared {
		if resolve == nil {
			return manifest{}, errors.New("provider desconhecido")
		}
		definition, err := resolve(data.WorkflowProvider)
		if err != nil {
			return manifest{}, err
		}
		root, marker, err := workflowPaths(knowledge, definition)
		if err != nil {
			return manifest{}, err
		}
		state, err := workflowLayout(root, marker)
		if err != nil || state == WorkflowUnchanged && !workflowSpecsValid(knowledge, root, definition) {
			return manifest{}, errors.New("workflow parcial")
		}
	}
	return data, nil
}

type restoreAudit struct {
	root *os.Root
	home string
	path string
}

// restoreAuthorization descreve a autorização dada na invocação, sem valores.
func restoreAuthorization(declared *DeclaredOrigins) string {
	if declared != nil && declared.Preauthorized {
		return "restore --use-declared-origins"
	}
	return "pending-confirmation"
}

func startRestoreAudit(home string, declared *DeclaredOrigins) (restoreAudit, restoreAttempt, error) {
	home = canonical(home)
	root, err := os.OpenRoot(home)
	if err != nil {
		return restoreAudit{}, restoreAttempt{}, err
	}
	closeOnError := true
	defer func() {
		if closeOnError {
			root.Close()
		}
	}()
	for _, directory := range []string{".cerne", ".cerne/audit"} {
		info, err := root.Lstat(directory)
		if errors.Is(err, os.ErrNotExist) {
			if err := root.Mkdir(directory, 0o700); err != nil {
				return restoreAudit{}, restoreAttempt{}, err
			}
			info, err = root.Lstat(directory)
		}
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return restoreAudit{}, restoreAttempt{}, errors.New("diretório de audit inseguro")
		}
		if err := secureAuditPath(filepath.Join(home, filepath.FromSlash(directory)), true); err != nil {
			return restoreAudit{}, restoreAttempt{}, err
		}
	}
	id, err := restoreID()
	if err != nil {
		return restoreAudit{}, restoreAttempt{}, err
	}
	rel := ".cerne/audit/restore-" + id + ".json"
	file, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return restoreAudit{}, restoreAttempt{}, err
	}
	if err := file.Close(); err != nil {
		return restoreAudit{}, restoreAttempt{}, err
	}
	if err := secureAuditPath(filepath.Join(home, filepath.FromSlash(rel)), false); err != nil {
		return restoreAudit{}, restoreAttempt{}, err
	}
	audit := restoreAudit{root: root, home: home, path: filepath.Join(home, filepath.FromSlash(rel))}
	attempt := restoreAttempt{
		Kind: "workspace-restore", Executor: "cerne", Operation: "restore",
		Authorization: restoreAuthorization(declared),
		Status:        "started", StartedAt: restoreTimestamp(),
		Phases: restorePhases{
			Knowledge: restorePhase{Operation: "clone", Status: "pending"},
		},
	}
	if err := audit.write(attempt); err != nil {
		return restoreAudit{}, restoreAttempt{}, err
	}
	closeOnError = false
	return audit, attempt, nil
}

func (audit restoreAudit) write(attempt restoreAttempt) error {
	content, err := json.MarshalIndent(attempt, "", "  ")
	if err != nil {
		return err
	}
	tempID, err := restoreID()
	if err != nil {
		return err
	}
	tempRel := ".cerne/audit/.restore-" + tempID + ".tmp"
	file, err := audit.root.OpenFile(tempRel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	tempPath := filepath.Join(audit.home, filepath.FromSlash(tempRel))
	defer audit.root.Remove(tempRel)
	if _, err := file.Write(append(content, '\n')); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := secureAuditPath(tempPath, false); err != nil {
		return err
	}
	return replaceRestoreAudit(tempPath, audit.path)
}

func restoreID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func restoreTimestamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func startRestorePhase(phase *restorePhase, operation string) {
	phase.Operation, phase.Status, phase.StartedAt = operation, "started", restoreTimestamp()
}

func finishRestorePhase(phase *restorePhase) {
	phase.Status, phase.FinishedAt = "succeeded", restoreTimestamp()
}

func finishRestorePhases(attempt *restoreAttempt, category string) {
	phases := []*restorePhase{&attempt.Phases.Knowledge}
	for index := range attempt.Phases.Repositories {
		phases = append(phases, &attempt.Phases.Repositories[index].restorePhase)
	}
	for _, phase := range phases {
		if phase.Status == "started" {
			phase.Status, phase.FinishedAt = "failed", restoreTimestamp()
			if phase.Failure == "" {
				phase.Failure = category
			}
		}
	}
}

func cleanupOwnedRestore(target, parent, prefix string, expected os.FileInfo) error {
	clean := filepath.Clean(target)
	if filepath.Dir(clean) != filepath.Clean(parent) || !strings.HasPrefix(filepath.Base(clean), prefix) {
		return errors.New("ownership do restore não confirmada")
	}
	info, err := os.Lstat(clean)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() || !os.SameFile(info, expected) {
		return errors.New("ownership do restore não confirmada")
	}
	return os.RemoveAll(clean)
}

func restorePathIdentity(path string) (os.FileInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return file.Stat()
}

func restoreFailure(code, cause, correction string) RestoreFailure {
	return RestoreFailure{Code: code, Cause: cause, Correction: correction}
}

func withRepository(err error, name string) error {
	var failure RestoreFailure
	if name == "" || !errors.As(err, &failure) || failure.Code == "cleanup-failed" {
		return err
	}
	failure.Repository = name
	return failure
}
