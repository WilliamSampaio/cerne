package teams

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/tools"
)

// Task is what the caller asks a team to do; the team never sets it (FR-009).
type Task struct {
	Goal               string   `json:"goal"`
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	Inputs             []string `json:"inputs"`
}

// Delivery is what a team hands back through the deliver tool.
type Delivery struct {
	Status    string   `json:"status"`
	Summary   string   `json:"summary"`
	Artifacts []string `json:"artifacts"`
	Evidence  []string `json:"evidence"`
	OpenItems []string `json:"open_items"`
}

// Statuses a delivery can have.
var Statuses = []string{"completed", "returned", "blocked", "failed"}

// Validate lists what is wrong with a delivery, in words the model can act on (FR-011). Empty means valid.
func Validate(delivery Delivery, criteria int, root string) []string {
	var problems []string
	if !slices.Contains(Statuses, delivery.Status) {
		problems = append(problems, fmt.Sprintf("status %q must be completed, returned, blocked or failed", delivery.Status))
	}
	if strings.TrimSpace(delivery.Summary) == "" {
		problems = append(problems, "summary is empty")
	}
	if delivery.Status == "completed" && len(delivery.Evidence) < criteria {
		problems = append(problems, fmt.Sprintf("completed needs one evidence entry per acceptance criterion: %d criteria, %d evidence entries", criteria, len(delivery.Evidence)))
	}
	for _, artifact := range delivery.Artifacts {
		if strings.HasPrefix(artifact, "https://") {
			continue
		}
		if slices.Contains(strings.FieldsFunc(artifact, func(r rune) bool { return r == '/' || r == '\\' }), "..") {
			problems = append(problems, fmt.Sprintf("artifact %q must not contain ..", artifact))
			continue
		}
		path, err := tools.Resolve(root, artifact)
		if err != nil {
			problems = append(problems, fmt.Sprintf("artifact %q is outside the working directory", artifact))
			continue
		}
		if _, err := os.Stat(path); err != nil {
			problems = append(problems, fmt.Sprintf("artifact %q does not exist in %s", artifact, filepath.Base(root)))
		}
	}
	return problems
}
