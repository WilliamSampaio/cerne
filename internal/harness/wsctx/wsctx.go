// Package wsctx reads Cerne workspace metadata through the public context command.
package wsctx

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var ErrRepoUnknown = errors.New("agent-repo-unknown")
var ErrNoWorkspace = errors.New("agent-repo-outside-workspace")

type Repository struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type Result struct {
	Mode           string            `json:"mode"`
	CWD            string            `json:"-"`
	WorkspaceName  string            `json:"workspace_name,omitempty"`
	Root           string            `json:"root,omitempty"`
	KnowledgePaths map[string]string `json:"knowledge_paths,omitempty"`
	Repositories   []Repository      `json:"repositories,omitempty"`
	Warning        string            `json:"warning,omitempty"`
}

func Load(ctx context.Context, cwd, repo string) (Result, error) {
	executable, err := os.Executable()
	if err != nil {
		return Result{Mode: "generic", CWD: cwd, Warning: "context unavailable; run cerne doctor"}, nil
	}
	return LoadExecutable(ctx, executable, cwd, repo)
}

func LoadExecutable(ctx context.Context, executable, cwd, repo string) (Result, error) {
	generic := Result{Mode: "generic", CWD: cwd}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	args := []string{"context", "--json"}
	if repo != "" {
		args = append(args, "--repo", repo)
	}
	command := exec.CommandContext(ctx, executable, args...)
	command.Dir = cwd
	output, _ := command.Output() // The context command returns 1 for valid JSON with status invalid.
	var report struct {
		SchemaVersion int    `json:"schema_version"`
		Status        string `json:"status"`
		Workspace     struct {
			Name string `json:"name"`
			Root string `json:"root"`
		} `json:"workspace"`
		Knowledge struct {
			Path      string `json:"path"`
			Product   string `json:"product_path"`
			Specs     string `json:"specs_path"`
			Decisions string `json:"decisions_path"`
			Policies  string `json:"policies_path"`
			Agents    string `json:"agents_path"`
			Pipelines string `json:"pipelines_path"`
		} `json:"knowledge"`
		Repositories []Repository `json:"repositories"`
		Problems     []struct {
			Code string `json:"code"`
		} `json:"problems"`
	}
	if json.Unmarshal(output, &report) != nil || report.SchemaVersion != 1 {
		generic.Warning = "context unavailable; run cerne doctor"
		return generic, nil
	}
	for _, problem := range report.Problems {
		if problem.Code == "workspace-not-found" {
			if repo != "" {
				return Result{}, ErrNoWorkspace
			}
			return generic, nil
		}
		if problem.Code == "repository-unknown" {
			return Result{}, ErrRepoUnknown
		}
	}
	if report.Status == "invalid" {
		codes := make([]string, 0, len(report.Problems))
		for _, problem := range report.Problems {
			codes = append(codes, problem.Code)
		}
		generic.Warning = strings.Join(codes, ", ") + ": run cerne doctor"
		return generic, nil
	}
	if report.Workspace.Root == "" || report.Status != "healthy" && report.Status != "warning" {
		generic.Warning = "context unavailable; run cerne doctor"
		return generic, nil
	}
	result := Result{Mode: "workspace", CWD: report.Workspace.Root, WorkspaceName: report.Workspace.Name, Root: report.Workspace.Root, Repositories: report.Repositories}
	result.KnowledgePaths = map[string]string{"root": report.Knowledge.Path, "product": report.Knowledge.Product, "specs": report.Knowledge.Specs, "decisions": report.Knowledge.Decisions, "policies": report.Knowledge.Policies, "agents": report.Knowledge.Agents, "pipelines": report.Knowledge.Pipelines}
	if repo != "" {
		for _, r := range result.Repositories {
			if r.Name == repo {
				result.CWD = r.Path
				return result, nil
			}
		}
		return Result{}, ErrRepoUnknown
	}
	if path := containing(result.Repositories, cwd); path != "" {
		result.CWD = path // started inside a repository: work there, as with --repo
	} else if len(result.Repositories) == 1 {
		result.CWD = result.Repositories[0].Path
	}
	return result, nil
}

// containing returns the path of the repository that holds dir, the deepest one if they nest, or "".
func containing(repositories []Repository, dir string) string {
	real := func(path string) string {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			return resolved
		}
		return filepath.Clean(path)
	}
	dir = real(dir)
	best := ""
	for _, repository := range repositories {
		rel, err := filepath.Rel(real(repository.Path), dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		if len(repository.Path) > len(best) {
			best = repository.Path
		}
	}
	return best
}
