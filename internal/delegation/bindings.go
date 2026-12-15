package delegation

import (
	"path/filepath"
	"slices"
	"strings"
)

const (
	DefaultTimeoutMinutes = 30
	MaxTimeoutMinutes     = 240
	DefaultCodexModel     = "gpt-6-sol"
	DefaultEffort         = "medium"
)

// BuiltinRuntimes são os runtimes com suporte pronto.
var BuiltinRuntimes = []string{"antigravity", "claude", "codex"}

// EffortLevels são os níveis de esforço aceitos, do menor ao maior.
var EffortLevels = []string{"low", "medium", "high", "xhigh", "max"}

// ResolvedBinding é a ligação que vale para um papel, com sua origem.
type ResolvedBinding struct {
	Binding
	Origin Origin
}

// Resolve devolve quem executa agent em root. Sem ligação, quem cumpre o papel é o próprio chat.
// root vazio considera somente as ligações globais.
func (settings Settings) Resolve(root, agent string) (ResolvedBinding, bool) {
	binding, ok := settings.Bindings[agent]
	origin := OriginGlobal
	if root != "" {
		if workspaceBinding, found := settings.Workspaces[CanonicalRoot(root)].Bindings[agent]; found {
			binding, ok, origin = workspaceBinding, true, OriginWorkspace
		}
	}
	if ok && binding.Runtime == "codex" && binding.Model == "" {
		binding.Model = DefaultCodexModel
	}
	if ok && binding.Effort == "" && settings.acceptsEffort(binding.Runtime) {
		binding.Effort = DefaultEffort
		if binding.Runtime == "antigravity" {
			if level := antigravityModelEffort(binding.Model); level != "" {
				binding.Effort = level
			}
		}
	}
	return ResolvedBinding{Binding: binding, Origin: origin}, ok
}

func (settings Settings) Blocked(root, runtime string) bool {
	return root != "" && slices.Contains(settings.Workspaces[CanonicalRoot(root)].Blocked, runtime)
}

func (settings Settings) KnownRuntime(name string) bool {
	_, custom := settings.Runtimes[name]
	return custom || slices.Contains(BuiltinRuntimes, name)
}

// Command devolve o comando de um runtime declarado, ou nil. Um nome com suporte pronto nunca usa um
// comando, mesmo que o arquivo editado à mão declare um.
func (settings Settings) Command(name string) []string {
	if slices.Contains(BuiltinRuntimes, name) {
		return nil
	}
	return settings.Runtimes[name].Command
}

// acceptsEffort informa se o runtime pode receber um nível de esforço.
func (settings Settings) acceptsEffort(name string) bool {
	if command := settings.Command(name); command != nil {
		return usesPlaceholder(command, "{effort}")
	}
	return name == "codex" || name == "claude" || name == "antigravity"
}

// usesPlaceholder não considera o executável, que nunca é substituído.
func usesPlaceholder(command []string, placeholder string) bool {
	return slices.ContainsFunc(command[1:], func(argument string) bool { return strings.Contains(argument, placeholder) })
}

func antigravityModelEffort(model string) string {
	for _, level := range EffortLevels {
		if strings.HasSuffix(model, "-"+level) {
			return level
		}
	}
	return ""
}

// Bind liga agent globalmente ou, com root, em um workspace.
func (settings *Settings) Bind(root, agent string, binding Binding) error {
	if !settings.KnownRuntime(binding.Runtime) {
		return Failure{Code: "runtime-not-found", Detail: binding.Runtime}
	}
	if command := settings.Command(binding.Runtime); command != nil {
		// Um modelo que o comando não recebe seria ignorado, mas apareceria no resultado e na auditoria.
		usesModel := usesPlaceholder(command, "{model}")
		if usesModel && binding.Model == "" {
			return Failure{Code: "runtime-model-required", Detail: binding.Runtime}
		}
		if !usesModel && binding.Model != "" {
			return Failure{Code: "runtime-model-unsupported", Detail: binding.Runtime}
		}
	}
	if binding.Effort != "" && !settings.acceptsEffort(binding.Runtime) {
		return Failure{Code: "runtime-effort-unsupported", Detail: binding.Runtime}
	}
	if binding.Runtime == "antigravity" && binding.Effort != "" {
		if level := antigravityModelEffort(binding.Model); level != "" && level != binding.Effort {
			return Failure{Code: "runtime-effort-conflict", Detail: binding.Model}
		}
	}
	if root == "" {
		if settings.Bindings == nil {
			settings.Bindings = map[string]Binding{}
		}
		settings.Bindings[agent] = binding
		return nil
	}
	settings.ChangeWorkspace(root, func(workspace *WorkspaceSettings) {
		if workspace.Bindings == nil {
			workspace.Bindings = map[string]Binding{}
		}
		workspace.Bindings[agent] = binding
	})
	return nil
}

func (settings *Settings) Unbind(root, agent string) {
	if root == "" {
		delete(settings.Bindings, agent)
		return
	}
	settings.ChangeWorkspace(root, func(workspace *WorkspaceSettings) { delete(workspace.Bindings, agent) })
}

func (settings *Settings) AddRuntime(name string, command []string) error {
	if !validID(name) || len(command) == 0 || !validExecutable(command[0]) {
		return Failure{Code: "runtime-invalid", Detail: name}
	}
	if settings.KnownRuntime(name) {
		return Failure{Code: "runtime-exists", Detail: name}
	}
	if settings.Runtimes == nil {
		settings.Runtimes = map[string]CustomRuntime{}
	}
	settings.Runtimes[name] = CustomRuntime{Command: command}
	return nil
}

// validExecutable aceita um nome, procurado no PATH, ou um caminho absoluto. Um caminho relativo poderia
// executar um arquivo do repositório.
func validExecutable(path string) bool {
	return path != "" && (filepath.IsAbs(path) || filepath.Base(path) == path)
}

func (settings *Settings) RemoveRuntime(name string) error {
	if _, ok := settings.Runtimes[name]; !ok {
		return Failure{Code: "runtime-not-found", Detail: name}
	}
	inUse := func(bindings map[string]Binding) bool {
		for _, binding := range bindings {
			if binding.Runtime == name {
				return true
			}
		}
		return false
	}
	used := inUse(settings.Bindings)
	for _, workspace := range settings.Workspaces {
		used = used || inUse(workspace.Bindings)
	}
	if used {
		return Failure{Code: "runtime-in-use", Detail: name}
	}
	delete(settings.Runtimes, name)
	return nil
}

func (settings *Settings) Block(root, runtime string, blocked bool) error {
	if blocked && !settings.KnownRuntime(runtime) {
		return Failure{Code: "runtime-not-found", Detail: runtime}
	}
	settings.ChangeWorkspace(root, func(workspace *WorkspaceSettings) {
		workspace.Blocked = slices.DeleteFunc(workspace.Blocked, func(name string) bool { return name == runtime })
		if blocked {
			workspace.Blocked = append(workspace.Blocked, runtime)
			slices.Sort(workspace.Blocked)
		}
	})
	return nil
}
