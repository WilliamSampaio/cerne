// Package chathook acrescenta e retira a triagem do Cerne na configuração dos chats que o usuário já
// usa, sem tocar no restante.
package chathook

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

const (
	event       = "UserPromptSubmit"
	hookTimeout = 5
	// hookMarker reconhece a entrada do Cerne mesmo depois de editada.
	hookMarker = "triage hook --runtime "
)

// Chats são os agentes de chat com interceptação.
var Chats = []string{"claude", "codex"}

var (
	ErrUnsafe   = errors.New("configuração insegura")
	ErrInvalid  = errors.New("configuração inválida")
	ErrModified = errors.New("configuração alterada depois da ativação")
	ErrCommand  = errors.New("caminho do Cerne não pode ser usado em um comando")
	ErrWrite    = errors.New("configuração não pôde ser gravada")
)

// Error associa a causa ao arquivo.
type Error struct {
	Kind error
	Path string
	Err  error
}

func (failure Error) Error() string { return failure.Kind.Error() + ": " + failure.Path }

func (failure Error) Unwrap() []error { return []error{failure.Kind, failure.Err} }

// Added é o que o Cerne acrescentou, guardado para remover somente isso.
type Added struct {
	Command     string
	Permissions []string
}

// Plan são as alterações calculadas, ainda não gravadas.
type Plan struct {
	Added Added
	Files []File
}

// File é a alteração de um arquivo. After nulo remove o arquivo.
type File struct {
	Path   string
	Before []byte
	After  []byte
	exists bool
	mode   os.FileMode
}

// Directory devolve onde o chat guarda a configuração do usuário.
func Directory(chat, home string, lookup func(string) (string, bool)) string {
	variable, name := "CLAUDE_CONFIG_DIR", ".claude"
	if chat == "codex" {
		variable, name = "CODEX_HOME", ".codex"
	}
	if value, ok := lookup(variable); ok && filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Join(home, name)
}

// Install calcula a ativação. previous é o que uma ativação anterior acrescentou.
func Install(chat, directory, executable string, previous Added) (Plan, error) {
	command, err := hookCommand(chat, executable)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Added: Added{Command: command}}
	settings, document, err := openSettings(chat, directory)
	if err != nil {
		return Plan{}, err
	}
	if err := removeHook(document, previous.Command, settings.Path); err != nil {
		return Plan{}, err
	}
	if err := addHook(document, command); err != nil {
		return Plan{}, Error{Kind: ErrInvalid, Path: settings.Path, Err: err}
	}
	if chat == "claude" {
		if err := removePermissions(document, previous.Permissions); err != nil {
			return Plan{}, Error{Kind: ErrInvalid, Path: settings.Path, Err: err}
		}
		if plan.Added.Permissions, err = addPermissions(document); err != nil {
			return Plan{}, Error{Kind: ErrInvalid, Path: settings.Path, Err: err}
		}
	}
	if settings.After, err = document.format(); err != nil {
		return Plan{}, Error{Kind: ErrInvalid, Path: settings.Path, Err: err}
	}
	plan.add(settings)
	if chat == "codex" {
		rules, err := openRules(directory)
		if err != nil {
			return Plan{}, err
		}
		rules.After = []byte(codexRules)
		plan.add(rules)
	}
	return plan, nil
}

// Uninstall calcula a remoção. Recusa quando o trecho do Cerne foi editado.
func Uninstall(chat, directory string, added Added) (Plan, error) {
	settings, document, err := openSettings(chat, directory)
	if err != nil {
		return Plan{}, err
	}
	var plan Plan
	if settings.exists {
		if err := removeHook(document, added.Command, settings.Path); err != nil {
			return Plan{}, err
		}
		if err := removePermissions(document, added.Permissions); err != nil {
			return Plan{}, Error{Kind: ErrInvalid, Path: settings.Path, Err: err}
		}
		if len(document.keys) > 0 {
			if settings.After, err = document.format(); err != nil {
				return Plan{}, Error{Kind: ErrInvalid, Path: settings.Path, Err: err}
			}
		}
		plan.add(settings)
	}
	if chat == "codex" {
		rules, err := openRules(directory)
		if err != nil {
			return Plan{}, err
		}
		plan.add(rules)
	}
	return plan, nil
}

// Apply grava os arquivos. Se um falhar, restaura os anteriores.
func (plan Plan) Apply() error {
	for index, file := range plan.Files {
		if err := file.write(file.After); err != nil {
			for _, done := range slices.Backward(plan.Files[:index]) {
				_ = done.restore()
			}
			return Error{Kind: ErrWrite, Path: file.Path, Err: err}
		}
	}
	return nil
}

// Revert desfaz um Apply concluído.
func (plan Plan) Revert() {
	for _, file := range slices.Backward(plan.Files) {
		_ = file.restore()
	}
}

func (plan *Plan) add(file File) {
	unchanged := file.exists && file.After != nil && bytes.Equal(file.Before, file.After)
	if unchanged || !file.exists && file.After == nil {
		return
	}
	plan.Files = append(plan.Files, file)
}

func (file File) restore() error {
	if !file.exists {
		return os.Remove(file.Path)
	}
	return replaceFile(file.Path, file.Before, file.mode)
}

// write confirma que o arquivo ainda é o que foi lido antes de trocá-lo.
func (file File) write(content []byte) error {
	current, err := openFile(file.Path)
	if err != nil {
		return err
	}
	if current.exists != file.exists || !bytes.Equal(current.Before, file.Before) {
		return errors.New("o arquivo mudou durante a operação")
	}
	if content == nil {
		return os.Remove(file.Path)
	}
	if err := os.MkdirAll(filepath.Dir(file.Path), 0o700); err != nil {
		return err
	}
	return replaceFile(file.Path, content, file.mode)
}

func replaceFile(path string, content []byte, mode os.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".cerne-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(content); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temp.Name(), mode); err != nil {
		return err
	}
	return privatefile.Replace(temp.Name(), path)
}

func openFile(path string) (File, error) {
	file := File{Path: path, mode: 0o600}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return file, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return File{}, Error{Kind: ErrUnsafe, Path: path, Err: err}
	}
	if file.Before, err = os.ReadFile(path); err != nil {
		return File{}, Error{Kind: ErrUnsafe, Path: path, Err: err}
	}
	file.exists, file.mode = true, info.Mode().Perm()
	return file, nil
}

func openSettings(chat, directory string) (File, *object, error) {
	name := "settings.json"
	if chat == "codex" {
		name = "hooks.json"
	}
	file, err := openFile(filepath.Join(directory, name))
	if err != nil {
		return File{}, nil, err
	}
	document, err := parseObject(file.Before)
	if err != nil {
		return File{}, nil, Error{Kind: ErrInvalid, Path: file.Path, Err: err}
	}
	return file, document, nil
}

// hookCommand usa aspas duplas e barras normais, aceitas pelos shells dos três sistemas.
func hookCommand(chat, executable string) (string, error) {
	executable = filepath.ToSlash(executable)
	if !filepath.IsAbs(executable) || strings.ContainsAny(executable, "\"$`\\%!\r\n") {
		return "", Error{Kind: ErrCommand, Path: executable}
	}
	return `"` + executable + `" ` + hookMarker + chat, nil
}

type hookEntry struct {
	Hooks []hookAction `json:"hooks"`
}

type hookAction struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

func hookFor(command string) json.RawMessage {
	return marshal(hookEntry{Hooks: []hookAction{{Type: "command", Command: command, Timeout: hookTimeout}}})
}

func addHook(document *object, command string) error {
	hooks, err := document.child("hooks")
	if err != nil {
		return err
	}
	entries, err := hooks.list(event)
	if err != nil {
		return err
	}
	hooks.setList(event, append(entries, hookFor(command)))
	document.setChild("hooks", hooks)
	return nil
}

// removeHook retira a entrada idêntica à gravada. Uma entrada do Cerne diferente foi editada.
func removeHook(document *object, command, path string) error {
	hooks, err := document.child("hooks")
	if err != nil {
		return Error{Kind: ErrInvalid, Path: path, Err: err}
	}
	entries, err := hooks.list(event)
	if err != nil {
		return Error{Kind: ErrInvalid, Path: path, Err: err}
	}
	var kept []json.RawMessage
	for _, entry := range entries {
		if command != "" && sameJSON(entry, hookFor(command)) {
			continue
		}
		if strings.Contains(string(entry), hookMarker) {
			return Error{Kind: ErrModified, Path: path}
		}
		kept = append(kept, entry)
	}
	if len(kept) != len(entries) {
		hooks.setList(event, kept)
		document.setChild("hooks", hooks)
	}
	return nil
}
