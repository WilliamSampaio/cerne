package delegation

import "slices"

const (
	DefaultTimeoutMinutes = 30
	MaxTimeoutMinutes     = 240
	DefaultCodexModel     = "gpt-6-sol"
)

// BuiltinRuntimes são os runtimes com suporte pronto.
var BuiltinRuntimes = []string{"claude", "codex", "gemini"}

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
	return ResolvedBinding{Binding: binding, Origin: origin}, ok
}

func (settings Settings) Blocked(root, runtime string) bool {
	return root != "" && slices.Contains(settings.Workspaces[CanonicalRoot(root)].Blocked, runtime)
}

func (settings Settings) KnownRuntime(name string) bool {
	_, custom := settings.Runtimes[name]
	return custom || slices.Contains(BuiltinRuntimes, name)
}

// Bind liga agent globalmente ou, com root, em um workspace.
func (settings *Settings) Bind(root, agent string, binding Binding) error {
	if !settings.KnownRuntime(binding.Runtime) {
		return Failure{Code: "runtime-not-found", Detail: binding.Runtime}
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
	if !validID(name) || len(command) == 0 || command[0] == "" {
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
