package teams

import (
	"encoding/json"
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
	// Kind, when set, is what the delivery must carry: dossier (Research) or opinion (Council) (spec 039).
	Kind string `json:"kind,omitempty"`
}

// Delivery is what a team hands back through the deliver tool.
type Delivery struct {
	Status    string   `json:"status"`
	Summary   string   `json:"summary"`
	Artifacts []string `json:"artifacts"`
	Evidence  []string `json:"evidence"`
	OpenItems []string `json:"open_items"`
	Dossier   *Dossier `json:"dossier,omitempty"`
	Opinion   *Opinion `json:"opinion,omitempty"`
}

// Dossier is what Research found: facts with sources, what goes against, and gaps. It never recommends.
type Dossier struct {
	Question       string          `json:"question"`
	Facts          []Claim         `json:"facts"`
	Against        []Claim         `json:"against"`
	Gaps           []string        `json:"gaps"`
	Sources        []Source        `json:"sources"`
	Recommendation json.RawMessage `json:"recommendation,omitempty"` // refused: Research does not recommend
}

// Claim is one statement and where it comes from (URLs or paths).
type Claim struct {
	Claim   string   `json:"claim"`
	Sources []string `json:"sources"`
}

// Source is a page or file Research read.
type Source struct {
	Ref       string `json:"ref"`
	Title     string `json:"title,omitempty"`
	FetchedAt string `json:"fetched_at,omitempty"`
}

// Opinion is one Council member's view.
type Opinion struct {
	Recommendation string   `json:"recommendation"`
	Risks          []string `json:"risks"`
	Assumptions    []string `json:"assumptions"`
	Question       *string  `json:"question"` // asks for more information when set
}

const (
	maxDossier = 64 << 10
	maxOpinion = 16 << 10
)

// ValidateKind lists what is wrong with what a dossier or opinion delivery carries. Only completed deliveries
// must carry it.
func ValidateKind(delivery Delivery, kind string) []string {
	if kind == "" || delivery.Status != "completed" {
		return nil
	}
	var problems []string
	switch kind {
	case "dossier":
		d := delivery.Dossier
		if d == nil {
			return []string{"completed needs dossier: question, facts (each with sources), against, gaps and sources"}
		}
		if len(d.Recommendation) > 0 {
			problems = append(problems, "dossier must not carry a recommendation; report facts, what goes against and gaps, and let the CEO decide")
		}
		if strings.TrimSpace(d.Question) == "" {
			problems = append(problems, "dossier question is empty")
		}
		for i, claims := range [][]Claim{d.Facts, d.Against} {
			for _, c := range claims {
				if strings.TrimSpace(c.Claim) == "" || len(c.Sources) == 0 {
					problems = append(problems, fmt.Sprintf("%s entry %q needs a claim and at least one source", []string{"facts", "against"}[i], c.Claim))
				}
			}
		}
		if data, _ := json.Marshal(d); len(data) > maxDossier {
			problems = append(problems, fmt.Sprintf("dossier is larger than %d bytes; keep the essentials", maxDossier))
		}
	case "opinion":
		o := delivery.Opinion
		if o == nil || strings.TrimSpace(o.Recommendation) == "" {
			return []string{"completed needs opinion with recommendation, risks, assumptions and question (null unless you need more information)"}
		}
		if data, _ := json.Marshal(o); len(data) > maxOpinion {
			problems = append(problems, fmt.Sprintf("opinion is larger than %d bytes", maxOpinion))
		}
	}
	return problems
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
