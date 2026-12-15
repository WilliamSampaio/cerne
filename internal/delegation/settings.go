package delegation

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

// Settings são as escolhas desta máquina, em ~/.cerne/delegation.json. Nunca vão para o knowledge.
type Settings struct {
	Version       int                          `json:"version"`
	Bindings      map[string]Binding           `json:"bindings,omitempty"`
	Runtimes      map[string]CustomRuntime     `json:"runtimes,omitempty"`
	Workspaces    map[string]WorkspaceSettings `json:"workspaces,omitempty"`
	Installations map[string]Installation      `json:"installations,omitempty"`
}

// Binding liga um papel a quem o executa. Model é repassado sem interpretação; Effort é um dos EffortLevels.
type Binding struct {
	Runtime string `json:"runtime"`
	Model   string `json:"model,omitempty"`
	Effort  string `json:"effort,omitempty"`
}

type CustomRuntime struct {
	Command []string `json:"command"`
}

// WorkspaceSettings são as exceções de um workspace. Triage ausente significa ativa.
type WorkspaceSettings struct {
	Triage         *bool              `json:"triage,omitempty"`
	Accepted       bool               `json:"accepted,omitempty"`
	Blocked        []string           `json:"blocked,omitempty"`
	Bindings       map[string]Binding `json:"bindings,omitempty"`
	TimeoutMinutes int                `json:"timeout_minutes,omitempty"`
}

// Installation registra o que foi acrescentado a um chat, para remover somente isso. Directory ausente
// vem de um registro anterior a esse campo.
type Installation struct {
	Version     int      `json:"version"`
	Directory   string   `json:"directory,omitempty"`
	Command     string   `json:"command"`
	Permissions []string `json:"permissions,omitempty"`
}

func SettingsPath(home string) string { return filepath.Join(home, ".cerne", "delegation.json") }

// LoadSettings devolve escolhas vazias quando o arquivo não existe.
func LoadSettings(home string) (Settings, error) {
	empty := Settings{Version: 1}
	file := SettingsPath(home)
	for _, item := range []struct {
		path      string
		directory bool
	}{{filepath.Dir(file), true}, {file, false}} {
		if err := privatefile.Validate(item.path, item.directory); errors.Is(err, os.ErrNotExist) {
			return empty, nil
		} else if err != nil {
			return Settings{}, Failure{Code: "settings-unsafe", Path: item.path, Err: err}
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return Settings{}, Failure{Code: "settings-unsafe", Path: file, Err: err}
	}
	var settings Settings
	if err := decodeStrict(data, &settings); err != nil {
		return Settings{}, Failure{Code: "settings-invalid", Path: file, Err: err}
	}
	if detail := settings.problem(); detail != "" {
		return Settings{}, Failure{Code: "settings-invalid", Reason: "invalid-value", Detail: detail, Path: file}
	}
	return settings, nil
}

// UpdateSettings lê, altera e grava as escolhas. Um erro de change não altera o arquivo.
func UpdateSettings(home string, change func(*Settings) error) error {
	settings, err := LoadSettings(home)
	if err != nil {
		return err
	}
	if err := change(&settings); err != nil {
		return err
	}
	file := SettingsPath(home)
	if detail := settings.problem(); detail != "" {
		return Failure{Code: "settings-invalid", Reason: "invalid-value", Detail: detail, Path: file}
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return Failure{Code: "settings-write-failed", Path: file, Err: err}
	}
	if err := privatefile.EnsureDir(filepath.Dir(file)); err != nil {
		return Failure{Code: "settings-unsafe", Path: filepath.Dir(file), Err: err}
	}
	if err := privatefile.Write(file, append(data, '\n')); err != nil {
		return Failure{Code: "settings-write-failed", Path: file, Err: err}
	}
	return nil
}

// problem devolve o campo inválido, ou vazio. Um valor editado à mão não pode virar comando inesperado.
func (settings Settings) problem() string {
	if settings.Version != 1 {
		return "version"
	}
	if !validBindings(settings.Bindings) {
		return "bindings"
	}
	for name, custom := range settings.Runtimes {
		if !validID(name) || len(custom.Command) == 0 || custom.Command[0] == "" {
			return "runtimes"
		}
	}
	for root, workspace := range settings.Workspaces {
		if !filepath.IsAbs(root) || !validBindings(workspace.Bindings) || workspace.TimeoutMinutes < 0 || workspace.TimeoutMinutes > MaxTimeoutMinutes {
			return "workspaces"
		}
	}
	for _, installation := range settings.Installations {
		if installation.Directory != "" && !filepath.IsAbs(installation.Directory) {
			return "installations"
		}
	}
	return ""
}

func validBindings(bindings map[string]Binding) bool {
	for agent, binding := range bindings {
		if !validID(agent) || !validID(binding.Runtime) || binding.Effort != "" && !slices.Contains(EffortLevels, binding.Effort) {
			return false
		}
	}
	return true
}

// CanonicalRoot identifica um workspace pelo caminho real.
func CanonicalRoot(root string) string {
	if absolute, err := filepath.Abs(root); err == nil {
		root = absolute
	}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	return filepath.Clean(root)
}

// TriageEnabled informa se a triagem age no workspace.
func (settings Settings) TriageEnabled(root string) bool {
	triage := settings.Workspaces[CanonicalRoot(root)].Triage
	return triage == nil || *triage
}

// ChangeWorkspace altera as exceções de um workspace e remove a entrada que ficar vazia.
func (settings *Settings) ChangeWorkspace(root string, change func(*WorkspaceSettings)) {
	root = CanonicalRoot(root)
	workspace := settings.Workspaces[root]
	change(&workspace)
	if workspace.Triage == nil && !workspace.Accepted && len(workspace.Blocked) == 0 && len(workspace.Bindings) == 0 && workspace.TimeoutMinutes == 0 {
		delete(settings.Workspaces, root)
		return
	}
	if settings.Workspaces == nil {
		settings.Workspaces = map[string]WorkspaceSettings{}
	}
	settings.Workspaces[root] = workspace
}
