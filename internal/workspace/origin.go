package workspace

import (
	"errors"
	"path/filepath"
	"strings"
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

// OriginOutcome é o que a leitura do remoto permite gravar. Nenhum valor carrega o endereço.
type OriginOutcome string

const (
	// OriginUnchecked: o chamador não forneceu leitor nem validador.
	OriginUnchecked OriginOutcome = ""
	// OriginRecorded: remoto aceito, gravável no manifesto.
	OriginRecorded OriginOutcome = "recorded"
	// OriginNone: sem remoto, remoto local ou repositório ilegível. Nada a avisar.
	OriginNone OriginOutcome = "none"
	// OriginRefused: credencial, formato recusado ou mais de uma URL. O valor nunca é exibido.
	OriginRefused OriginOutcome = "refused"
)

// recordedOrigin lê e valida o remoto origin de path. Só devolve a origem quando ela pode ser gravada.
func recordedOrigin(path string, read ReadOrigin, validate ValidateOrigin) (string, OriginOutcome) {
	if read == nil || validate == nil {
		return "", OriginUnchecked
	}
	origin, err := read(path)
	switch {
	case errors.Is(err, ErrOriginAmbiguous):
		return "", OriginRefused
	case err != nil:
		return "", OriginNone
	}
	if validate(origin) == nil {
		return origin, OriginRecorded
	}
	if localOrigin(origin) {
		return "", OriginNone
	}
	return "", OriginRefused
}

// localOrigin reconhece um remoto que aponta para o disco: ele não serve para restaurar em outra
// máquina e não é motivo de aviso.
func localOrigin(origin string) bool {
	return filepath.IsAbs(origin) || strings.HasPrefix(origin, ".") || strings.HasPrefix(origin, "/") ||
		strings.HasPrefix(strings.ToLower(origin), "file:")
}

// OriginState compara a origem gravada com o remoto atual, sem gravar.
type OriginState string

const (
	OriginStateRecorded OriginState = "recorded"
	OriginStateMissing  OriginState = "missing"
	OriginStateDiffers  OriginState = "differs"
	OriginStateNone     OriginState = "none"
	OriginStateRefused  OriginState = "refused"
)

// CompareOrigin devolve o estado da origem de uma entrada cuja pasta é path.
func CompareOrigin(path string, entry RepositoryEntry, read ReadOrigin, validate ValidateOrigin) OriginState {
	origin, outcome := recordedOrigin(path, read, validate)
	switch {
	case outcome == OriginRefused:
		return OriginStateRefused
	case outcome != OriginRecorded:
		return OriginStateNone
	case entry.Origin == "":
		return OriginStateMissing
	case entry.Origin != origin:
		return OriginStateDiffers
	}
	return OriginStateRecorded
}

// OriginWarning é um repositório presente cuja origem falta no manifesto ou difere do remoto atual.
type OriginWarning struct {
	Name, Path string
	State      OriginState
}

// OriginWarnings lê o manifesto do workspace em root e devolve, sem gravar, os repositórios com
// origem ausente ou divergente. Um manifesto ilegível não gera aviso: outros diagnósticos o relatam.
func OriginWarnings(root string, read ReadOrigin, validate ValidateOrigin) []OriginWarning {
	data, err := readManifest(filepath.Join(root, "knowledge", "cerne.json"))
	if err != nil || data.VersionErr != nil {
		return nil
	}
	var warnings []OriginWarning
	for _, entry := range data.Repositories {
		path, err := repositoryPath(root, entry)
		if err != nil || regularDir(path) != nil {
			continue
		}
		if state := CompareOrigin(path, entry, read, validate); state == OriginStateMissing || state == OriginStateDiffers {
			warnings = append(warnings, OriginWarning{Name: entry.Name, Path: path, State: state})
		}
	}
	return warnings
}
