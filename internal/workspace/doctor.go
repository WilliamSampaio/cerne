package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Severity int

const (
	Pass Severity = iota
	Warning
	Error
)

type Status string

const (
	Healthy  Status = "healthy"
	Warnings Status = "warning"
	Invalid  Status = "invalid"
)

type CheckResult struct {
	ID   string
	Code string
	// Target nomeia a entidade a que o check se refere quando um mesmo ID cobre várias — hoje, cada
	// repositório adicional registrado. Fica fora do texto traduzido: a camada de tradução resolve
	// Detail por chave estática (ID+"."+Code) e descartaria conteúdo dinâmico embutido nele.
	Target     string
	Label      string
	Severity   Severity
	Detail     string
	Correction string
}

type Diagnosis struct {
	Root   string
	Checks []CheckResult
	Status Status
}

type RepositoryFacts struct {
	RequestedRoot string
	WorktreeRoot  string
	CommonDir     string
}

type AccessOutcome string

const (
	AccessAllowed AccessOutcome = "allowed"
	AccessDenied  AccessOutcome = "denied"
	AccessUnknown AccessOutcome = "unknown"
)

type AccessResult struct {
	Path   string
	Read   AccessOutcome
	Write  AccessOutcome
	Reason string
}

type GitInspect func(string) (RepositoryFacts, error)
type AccessCheck func(string) AccessResult

func Doctor(root string, inspectGit GitInspect, checkAccess AccessCheck) Diagnosis {
	return doctor(root, inspectGit, checkAccess, nil)
}

func DoctorWithWorkflow(root string, inspectGit GitInspect, checkAccess AccessCheck, resolve WorkflowResolver) Diagnosis {
	return doctor(root, inspectGit, checkAccess, resolve)
}

func doctor(root string, inspectGit GitInspect, checkAccess AccessCheck, resolve WorkflowResolver) Diagnosis {
	root = canonical(root)
	knowledge := filepath.Join(root, "knowledge")
	manifestPath := filepath.Join(knowledge, "cerne.json")

	manifest, manifestErr := readManifest(manifestPath)
	knowledgeOK := regularDir(knowledge) == nil
	knowledgeGit, knowledgeGitErr := inspectRepository(inspectGit, knowledge)
	members := []doctorMember{{Name: "knowledge", Path: knowledge, Facts: knowledgeGit, Err: knowledgeGitErr}}
	for _, participant := range registeredRepositories(root, manifest, nil) {
		if participant.Broken {
			continue
		}
		facts, err := inspectRepository(inspectGit, participant.Path)
		members = append(members, doctorMember{Name: participant.Name, Path: participant.Path, Facts: facts, Err: err})
	}

	checks := []CheckResult{
		manifestCheck(root, manifest, manifestErr),
		dirCheck("knowledge", "Repositório de conhecimento", knowledgeOK),
		gitIndependenceCheck(inspectGit, members),
		versioningIsolationCheck(inspectGit, members),
		manifestPathsCheck(manifestErr),
		knowledgeDirectoriesCheck(knowledge, knowledgeOK, manifest.WorkflowDeclared),
		gitAvailableCheck(inspectGit),
		permissionsCheck(checkAccess, manifestPath, knowledge, knowledgeOK, members[1:], manifest.WorkflowDeclared),
		manifestVersionCheck(manifestErr, manifest.VersionErr),
	}
	if manifest.WorkflowDeclared || manifest.WorkflowErr != nil {
		checks = append(checks, workflowCheck(knowledge, manifest, resolve))
	}
	checks = append(checks, repositoryChecks(root, manifest)...)
	status := Healthy
	for _, check := range checks {
		if check.Severity == Error {
			status = Invalid
			break
		}
		if check.Severity == Warning {
			status = Warnings
		}
	}
	return Diagnosis{Root: root, Checks: checks, Status: status}
}

// doctorMember é um repositório presente no disco, com os fatos Git lidos uma vez para todos os checks.
type doctorMember struct {
	Name  string
	Path  string
	Facts RepositoryFacts
	Err   error
}

func manifestCheck(root string, data manifest, err error) CheckResult {
	var field manifestFieldError
	if errors.Is(err, errManifestOutdated) {
		return check("manifest", "outdated", "Manifesto", Error, "formato anterior", manifestOutdatedCorrection)
	}
	if errors.As(err, &field) {
		result := check("manifest", "field-rejected", "Manifesto", Error, "campo recusado", "corrija o campo em knowledge/cerne.json")
		result.Target = field.Field
		return result
	}
	if err != nil {
		return check("manifest", "invalid", "Manifesto", Error, "inválido ou ilegível", "corrija knowledge/cerne.json")
	}
	if data.Name != filepath.Base(root) {
		return check("manifest", "name-mismatch", "Manifesto", Warning, "name válido difere do nome da raiz", "alinhe o manifesto ou renomeie o workspace")
	}
	return check("manifest", "readable", "Manifesto", Pass, "legível", "")
}

func dirCheck(id, label string, ok bool) CheckResult {
	if !ok {
		return check(id, "missing", label, Error, "não encontrado como diretório regular", "crie ou restaure o diretório esperado")
	}
	return check(id, "found", label, Pass, "encontrado", "")
}

// gitIndependenceCheck confirma que cada repositório presente é a raiz Git da própria pasta e que
// nenhum par compartilha histórico.
func gitIndependenceCheck(inspect GitInspect, members []doctorMember) CheckResult {
	if inspect == nil {
		return check("git-independence", "git-unavailable", "Independência Git", Error, "Git indisponível", "instale o Git e disponibilize-o no PATH")
	}
	for index, member := range members {
		if member.Err != nil || !samePath(member.Facts.WorktreeRoot, member.Path) {
			result := check("git-independence", "roots-unconfirmed", "Independência Git", Error, "raízes Git próprias não confirmadas", "inicialize cada repositório do workspace como repositório Git independente")
			result.Target = member.Name
			return result
		}
		for _, other := range members[:index] {
			if samePath(member.Facts.CommonDir, other.Facts.CommonDir) {
				result := check("git-independence", "history-shared", "Independência Git", Error, "histórico Git compartilhado", "use repositórios Git independentes")
				result.Target = member.Name
				return result
			}
		}
	}
	return check("git-independence", "independent", "Independência Git", Pass, "raízes e históricos distintos", "")
}

func versioningIsolationCheck(inspect GitInspect, members []doctorMember) CheckResult {
	if inspect == nil {
		return check("versioning-isolation", "git-unavailable", "Isolamento de versionamento", Error, "Git indisponível", "instale o Git e disponibilize-o no PATH")
	}
	for index, member := range members {
		for _, other := range members[:index] {
			if containsPath(member.Path, other.Path) || containsPath(other.Path, member.Path) {
				result := check("versioning-isolation", "repository-contained", "Isolamento de versionamento", Error, "um repositório contém o outro", "mantenha os repositórios em pastas separadas")
				result.Target = member.Name
				return result
			}
			if member.Err != nil || other.Err != nil {
				return check("versioning-isolation", "boundaries-unconfirmed", "Isolamento de versionamento", Error, "limites Git não confirmados", "corrija os repositórios Git locais")
			}
			if containsPath(member.Facts.WorktreeRoot, other.Facts.WorktreeRoot) || containsPath(other.Facts.WorktreeRoot, member.Facts.WorktreeRoot) {
				result := check("versioning-isolation", "worktree-contained", "Isolamento de versionamento", Error, "um worktree contém o outro", "separe os repositórios Git")
				result.Target = member.Name
				return result
			}
		}
	}
	return check("versioning-isolation", "isolated", "Isolamento de versionamento", Pass, "nenhum repositório contém o outro", "")
}

func manifestPathsCheck(manifestErr error) CheckResult {
	if errors.Is(manifestErr, errManifestOutdated) {
		return check("manifest-paths", "manifest-outdated", "Caminhos do manifesto", Error, "formato anterior impede resolver caminhos", manifestOutdatedCorrection)
	}
	if manifestErr != nil {
		return check("manifest-paths", "manifest-invalid", "Caminhos do manifesto", Error, "manifesto inválido impede resolver caminhos", "corrija knowledge/cerne.json")
	}
	return check("manifest-paths", "valid", "Caminhos do manifesto", Pass, "válidos", "")
}

func knowledgeDirectoriesCheck(knowledge string, knowledgeOK, workflowDeclared bool) CheckResult {
	if !knowledgeOK {
		return check("knowledge-directories", "knowledge-unavailable", "Diretórios obrigatórios", Error, "knowledge indisponível", "restaure o repositório de conhecimento")
	}
	directories := commonKnowledgeDirectories(knowledge)
	if !workflowDeclared {
		directories = append(directories, filepath.Join(knowledge, "specs"))
	}
	for _, dir := range directories {
		if err := regularDir(dir); err != nil {
			return check("knowledge-directories", "required-missing", "Diretórios obrigatórios", Error, "diretório obrigatório ausente ou inválido", "restaure product, specs, decisions, policies e runs")
		}
	}
	if workflowDeclared {
		return check("knowledge-directories", "found-without-specs", "Diretórios obrigatórios", Pass, "product, decisions, policies e runs encontrados", "")
	}
	return check("knowledge-directories", "found", "Diretórios obrigatórios", Pass, "product, specs, decisions, policies e runs encontrados", "")
}

func workflowCheck(knowledge string, data manifest, resolve WorkflowResolver) CheckResult {
	if data.WorkflowErr != nil {
		return check("workflow", "config-invalid", "Workflow", Error, "configuração inválida", "corrija o objeto workflow.provider no manifesto")
	}
	if resolve == nil {
		return check("workflow", "resolve-failed", "Workflow", Error, "provider não pôde ser resolvido", "execute doctor com uma versão atualizada do Cerne")
	}
	definition, err := resolve(data.WorkflowProvider)
	if err != nil {
		return check("workflow", "unknown-provider", "Workflow", Error, "provider desconhecido", "use speckit ou openspec em um novo workspace")
	}
	root, marker, err := workflowPaths(knowledge, definition)
	if err != nil {
		return check("workflow", "definition-invalid", "Workflow", Error, "definição inválida", "atualize o Cerne")
	}
	state, err := workflowLayout(root, marker)
	if err != nil {
		return check("workflow", "layout-invalid", "Workflow", Error, "estrutura inválida ou parcial", "resolva a estrutura do provider antes de executar setup")
	}
	if state == WorkflowPending {
		if definition.Available {
			return check("workflow", "configured-pending", "Workflow", Warning, "configurado, mas pendente", "execute cerne workflow setup")
		}
		return check("workflow", "executable-missing", "Workflow", Warning, "executável ausente; workflow pendente", "instale o provider e execute cerne workflow setup")
	}
	if !workflowSpecsValid(knowledge, root, definition) {
		return check("workflow", "specs-missing", "Workflow", Error, "diretório canônico de especificações ausente", "restaure a estrutura do provider")
	}
	if !definition.Available {
		return check("workflow", "materialized-executable-missing", "Workflow", Warning, "materializado; executável ausente", "instale o provider para executar comandos do workflow")
	}
	return check("workflow", "ready", "Workflow", Pass, "materializado e disponível", "")
}

func gitAvailableCheck(inspect GitInspect) CheckResult {
	if inspect == nil {
		return check("git-available", "unavailable", "Git", Error, "indisponível", "instale o Git e disponibilize-o no PATH")
	}
	return check("git-available", "available", "Git", Pass, "disponível", "")
}

func permissionsCheck(access AccessCheck, manifestPath, knowledge string, knowledgeOK bool, repositories []doctorMember, workflowDeclared bool) CheckResult {
	if access == nil {
		return check("permissions", "unconfirmed", "Permissões", Warning, "não foi possível confirmar permissões", "verifique leitura e escrita manualmente")
	}
	paths := []string{manifestPath}
	if knowledgeOK {
		paths = append(paths, knowledge)
		directories := commonKnowledgeDirectories(knowledge)
		if !workflowDeclared {
			directories = append(directories, filepath.Join(knowledge, "specs"))
		}
		paths = append(paths, directories...)
	}
	for _, repository := range repositories {
		paths = append(paths, repository.Path)
	}
	unknown := false
	for _, path := range paths {
		result := access(path)
		if result.Read == AccessDenied || result.Write == AccessDenied {
			return check("permissions", "denied", "Permissões", Error, "leitura ou escrita negada", "ajuste permissões do workspace")
		}
		unknown = unknown || result.Read == AccessUnknown || result.Write == AccessUnknown
	}
	if unknown {
		return check("permissions", "read-write-unconfirmed", "Permissões", Warning, "não foi possível confirmar leitura e escrita", "verifique permissões do workspace")
	}
	return check("permissions", "confirmed", "Permissões", Pass, "leitura e escrita confirmadas", "")
}

func manifestVersionCheck(manifestErr, versionErr error) CheckResult {
	if errors.Is(manifestErr, errManifestOutdated) {
		return check("manifest-version", "outdated", "Versão do manifesto", Error, "versão 1 ou 2, anterior à suportada", manifestOutdatedCorrection)
	}
	if manifestErr != nil {
		return check("manifest-version", "unreadable", "Versão do manifesto", Error, "manifesto inválido impede confirmar a versão", "corrija knowledge/cerne.json")
	}
	if versionErr != nil {
		return check("manifest-version", "unsupported", "Versão do manifesto", Error, "versão não suportada", manifestVersionCorrection)
	}
	return check("manifest-version", "supported", "Versão do manifesto", Pass, "versão 3 suportada", "")
}

func regularDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("não é diretório regular")
	}
	return nil
}

func inspectRepository(inspect GitInspect, path string) (RepositoryFacts, error) {
	if inspect == nil {
		return RepositoryFacts{}, errors.New("Git indisponível")
	}
	return inspect(path)
}

func check(id, code, label string, severity Severity, detail, correction string) CheckResult {
	return CheckResult{ID: id, Code: code, Label: label, Severity: severity, Detail: detail, Correction: correction}
}

func canonical(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	abs = filepath.Clean(abs)
	// Resolve o ancestral existente mais próximo e acrescenta o resto, para que um caminho ainda
	// inexistente compare igual aos já resolvidos (nomes curtos no Windows, /var no macOS).
	rest := ""
	for current := abs; ; current = filepath.Dir(current) {
		if resolved, err := filepath.EvalSymlinks(current); err == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return abs
		}
		rest = filepath.Join(filepath.Base(current), rest)
	}
}

func samePath(left, right string) bool {
	left = canonical(left)
	right = canonical(right)
	leftInfo, leftErr := os.Stat(left)
	rightInfo, rightErr := os.Stat(right)
	if leftErr == nil && rightErr == nil {
		return os.SameFile(leftInfo, rightInfo)
	}
	return left == right
}

func containsPath(parent, child string) bool {
	parent = canonical(parent)
	child = canonical(child)
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func noSymlink(path string) error {
	for {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("link não permitido")
		}
		parent := filepath.Dir(path)
		if parent == path {
			return nil
		}
		path = parent
	}
}

// repositoryChecks emite um check por repositório registrado. O ID é fixo para que a camada de
// tradução resolva o texto por chave estática; o nome da entrada viaja em Target.
func repositoryChecks(root string, data manifest) []CheckResult {
	participants := registeredRepositories(root, data, nil)
	checks := make([]CheckResult, 0, len(participants))
	for index, participant := range participants {
		result := check("repository", "found", "Repositório", Pass, "encontrado", "")
		switch {
		case participant.PathInside:
			result = check("repository", "path-inside", "Repositório", Error, "path aponta para dentro do workspace", "remova o path e deixe a pasta na raiz com o nome do repositório")
		case participant.Broken:
			result = check("repository", "missing", "Repositório", Error,
				"não encontrado como diretório regular: "+participant.Path,
				"restaure o diretório ou remova o registro com cerne unlink")
		case filepath.IsAbs(filepath.FromSlash(data.Repositories[index].Path)):
			result = check("repository", "path-not-portable", "Repositório", Warning, "path absoluto só vale nesta máquina", "use um path relativo à raiz do workspace")
		}
		result.Target = participant.Name
		checks = append(checks, result)
	}
	return checks
}
