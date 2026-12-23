package delegation

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

// auditRecord descreve um passo delegado. Não tem campo para tarefa, resposta ou saída do runtime.
type auditRecord struct {
	SchemaVersion int         `json:"schema_version"`
	ID            string      `json:"id"`
	Demand        string      `json:"demand"`
	Executor      string      `json:"executor"`
	Workspace     string      `json:"workspace"`
	Pipeline      string      `json:"pipeline"`
	Stage         string      `json:"stage"`
	Agent         string      `json:"agent"`
	Access        string      `json:"access"`
	Runtime       string      `json:"runtime"`
	Model         string      `json:"model,omitempty"`
	Effort        string      `json:"effort,omitempty"`
	Repository    string      `json:"repository"`
	References    []string    `json:"references,omitempty"`
	Skills        []string    `json:"skills,omitempty"`
	Authorization string      `json:"authorization"`
	Status        string      `json:"status"`
	Changes       []Change    `json:"changes,omitempty"`
	Violations    []Violation `json:"violations,omitempty"`
	Usage         *Usage      `json:"usage,omitempty"`
	Steps         []Step      `json:"steps,omitempty"`
	StartedAt     string      `json:"started_at"`
	FinishedAt    string      `json:"finished_at,omitempty"`
}

func writeAudit(home string, record auditRecord) error {
	directory := filepath.Join(home, ".cerne", "audit")
	for _, path := range []string{filepath.Dir(directory), directory} {
		if err := privatefile.EnsureDir(path); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return privatefile.Write(filepath.Join(directory, "delegation-"+record.ID+".json"), append(data, '\n'))
}

// demandHistory conta os passos de escrita já iniciados em uma demanda e reúne os arquivos que eles
// mudaram, sem repetir caminho. Um registro ilegível impede a contagem, e com ela a escrita.
func demandHistory(home, demand string) (int, []Change, error) {
	directory := filepath.Join(home, ".cerne", "audit")
	entries, err := os.ReadDir(directory)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, nil, err
	}
	count, changes, seen := 0, []Change{}, map[string]bool{}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "delegation-") {
			continue
		}
		file := filepath.Join(directory, entry.Name())
		data, err := os.ReadFile(file)
		if err != nil {
			return 0, nil, err
		}
		var record auditRecord
		if err := json.Unmarshal(data, &record); err != nil {
			return 0, nil, fmt.Errorf("%s: %w", file, err)
		}
		if record.Demand == demand && record.Access == Write {
			count++
			for _, change := range record.Changes {
				key := change.Repository + "\x00" + change.Path
				if !seen[key] {
					seen[key] = true
					changes = append(changes, change)
				}
			}
		}
	}
	return count, changes, nil
}

func timestamp(moment time.Time) string { return moment.UTC().Format(time.RFC3339Nano) }
