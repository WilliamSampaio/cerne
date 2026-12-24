package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCurrentStatusLocatesNearestWorkspaceAndReportsCleanRepositories(t *testing.T) {
	root := newDoctorWorkspace(t, "example")
	mkRepo(t, root, "app")
	registerRepos(t, root, RepositoryEntry{Name: "app"})
	start := filepath.Join(root, "knowledge", "product")

	got, err := CurrentStatus(start, fakeGitStatus(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got.ProjectName != "example" || !samePath(got.Root, root) || len(got.Repositories) != 2 {
		t.Fatalf("relatório = %#v", got)
	}
	if got.Repositories[0].Name != "knowledge" || got.Repositories[1].Name != "app" {
		t.Fatalf("ordem dos repositórios = %#v", got.Repositories)
	}
	for _, repository := range got.Repositories {
		if repository.State != RepositoryClean || repository.Branch != "main" ||
			repository.Commit != "sem commits" || repository.ModifiedCount != 0 ||
			repository.StagedCount != 0 || repository.UntrackedCount != 0 {
			t.Fatalf("repositório limpo = %#v", repository)
		}
	}
}

func TestCurrentStatusWithOnlyKnowledge(t *testing.T) {
	got, err := CurrentStatus(newDoctorWorkspace(t, "example"), fakeGitStatus(nil, nil))
	if err != nil || len(got.Repositories) != 1 || got.Repositories[0].Name != "knowledge" {
		t.Fatalf("relatório = %#v, %v", got, err)
	}
}

func TestCurrentStatusClassifiesPendingDetachedHeadAndNoCommits(t *testing.T) {
	root := newDoctorWorkspace(t, "example")
	app := mkRepo(t, root, "app")
	registerRepos(t, root, RepositoryEntry{Name: "app"})
	overrides := map[string]GitRepositoryStatus{
		app: {Branch: "detached-head", Commit: "no-commits", ModifiedCount: 2, StagedCount: 1, UntrackedCount: 3},
	}
	got, err := CurrentStatus(root, fakeGitStatus(overrides, nil))
	if err != nil {
		t.Fatal(err)
	}
	report := got.Repositories[1]
	if report.State != RepositoryPending || report.Branch != "detached-head" || report.Commit != "no-commits" ||
		report.ModifiedCount != 2 || report.StagedCount != 1 || report.UntrackedCount != 3 {
		t.Fatalf("repositório pendente = %#v", report)
	}
}

func TestCurrentStatusAcceptsExternalRepository(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	external := mkRepo(t, parent, "external")
	for _, path := range []string{"../external", filepath.ToSlash(canonical(external))} {
		registerRepos(t, root, RepositoryEntry{Name: "external", Path: path})
		got, err := CurrentStatus(root, fakeGitStatus(nil, nil))
		if err != nil || !samePath(got.Repositories[1].Path, external) {
			t.Fatalf("path %q: %#v, %v", path, got, err)
		}
	}
}

func TestCurrentStatusReportsOriginStates(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	app := mkRepo(t, root, "app")
	api := mkRepo(t, parent, "api")
	registerRepos(t, root, RepositoryEntry{Name: "app"}, RepositoryEntry{Name: "api", Path: "../api", Origin: "https://host/old.git"})
	read, validate := fakeOrigins(map[string]string{app: "https://host/app.git", api: "https://host/api.git"})
	got, err := CurrentStatusWithOrigins(root, fakeGitStatus(nil, nil), read, validate)
	if err != nil {
		t.Fatal(err)
	}
	if got.Repositories[0].Origin != "" || got.Repositories[1].Origin != OriginStateMissing || got.Repositories[2].Origin != OriginStateDiffers {
		t.Fatalf("estados = %#v", got.Repositories)
	}
	before := readFileForWorkspaceTest(t, filepath.Join(root, "knowledge", "cerne.json"))
	if _, err := CurrentStatusWithOrigins(root, fakeGitStatus(nil, nil), read, validate); err != nil || readFileForWorkspaceTest(t, filepath.Join(root, "knowledge", "cerne.json")) != before {
		t.Fatal("status gravou o manifesto")
	}
}

func TestCurrentStatusAcceptsOpaqueWorkflowAndRejectsMalformedWorkflow(t *testing.T) {
	root := newDoctorWorkspace(t, "example")
	writeManifest(t, root, `{"name":"example","version":3,"repositories":[],"workflow":{"provider":"future"}}`)
	if _, err := CurrentStatus(root, fakeGitStatus(nil, nil)); err != nil {
		t.Fatal(err)
	}
	writeManifest(t, root, `{"name":"example","version":3,"repositories":[],"workflow":{"provider":""}}`)
	if _, err := CurrentStatus(root, fakeGitStatus(nil, nil)); err == nil {
		t.Fatal("workflow malformado aceito")
	}
}

func TestCurrentStatusFailures(t *testing.T) {
	cases := map[string]func(*testing.T) (string, GitStatus, string, string){
		"workspace not found": func(t *testing.T) (string, GitStatus, string, string) {
			return t.TempDir(), fakeGitStatus(nil, nil), "workspace-not-found", ""
		},
		"missing manifest in candidate workspace": func(t *testing.T) (string, GitStatus, string, string) {
			root := newDoctorWorkspace(t, "example")
			if err := os.Remove(filepath.Join(root, "knowledge", "cerne.json")); err != nil {
				t.Fatal(err)
			}
			return root, fakeGitStatus(nil, nil), "manifest-missing", ""
		},
		"malformed manifest": func(t *testing.T) (string, GitStatus, string, string) {
			root := newDoctorWorkspace(t, "example")
			writeManifest(t, root, `{`)
			return root, fakeGitStatus(nil, nil), "manifest-invalid", ""
		},
		"previous format": func(t *testing.T) (string, GitStatus, string, string) {
			root := newDoctorWorkspace(t, "example")
			writeManifest(t, root, `{"name":"example","version":2,"repositories":[{"name":"source","path":"../source","primary":true}]}`)
			return root, fakeGitStatus(nil, nil), "manifest-outdated", ""
		},
		"primary": func(t *testing.T) (string, GitStatus, string, string) {
			root := newDoctorWorkspace(t, "example")
			writeManifest(t, root, `{"name":"example","version":3,"repositories":[{"name":"app","primary":true}]}`)
			return root, fakeGitStatus(nil, nil), "repository-primary-removed", "repositories[0].primary"
		},
		"invalid knowledge repository": func(t *testing.T) (string, GitStatus, string, string) {
			root := newDoctorWorkspace(t, "example")
			failures := map[string]error{filepath.Join(root, "knowledge"): errors.New("not git")}
			return root, fakeGitStatus(nil, failures), "git-status-failed", ""
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			start, collect, code, path := setup(t)
			_, err := CurrentStatus(start, collect)
			var failure StatusFailure
			if !errors.As(err, &failure) || failure.Code != code || failure.Correction == "" || path != "" && failure.Path != path {
				t.Fatalf("erro = %#v", err)
			}
		})
	}
}

func fakeGitStatus(overrides map[string]GitRepositoryStatus, failures map[string]error) GitStatus {
	statuses := map[string]GitRepositoryStatus{}
	for path, status := range overrides {
		statuses[canonical(path)] = status
	}
	errorsByPath := map[string]error{}
	for path, err := range failures {
		errorsByPath[canonical(path)] = err
	}
	return func(path string) (GitRepositoryStatus, error) {
		path = canonical(path)
		if err, ok := errorsByPath[path]; ok {
			return GitRepositoryStatus{}, err
		}
		if status, ok := statuses[path]; ok {
			status.Path = path
			return status, nil
		}
		return GitRepositoryStatus{Path: path, Branch: "main", Commit: "sem commits"}, nil
	}
}

// Uma entrada quebrada é reportada inválida sem impedir o relato das demais.
func TestCurrentStatusBrokenRegisteredRepositoryDoesNotAbort(t *testing.T) {
	root, parent := newRepoWorkspace(t)
	mkRepo(t, parent, "frontend")
	registerRepos(t, root,
		RepositoryEntry{Name: "frontend", Path: "../frontend"},
		RepositoryEntry{Name: "sumido", Path: "../nao-existe"},
	)
	got, err := CurrentStatus(root, fakeGitStatus(nil, nil))
	if err != nil {
		t.Fatalf("entrada quebrada abortou o relato: %v", err)
	}
	names := []string{}
	for _, repository := range got.Repositories {
		names = append(names, repository.Name)
	}
	if !reflect.DeepEqual(names, []string{"knowledge", "frontend", "sumido"}) || got.Repositories[2].State != RepositoryInvalid || got.Repositories[1].State == RepositoryInvalid {
		t.Fatalf("repositórios = %#v", got.Repositories)
	}
}
