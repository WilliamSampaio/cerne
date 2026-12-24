package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/localization"
	"github.com/WilliamSampaio/cerne-cli/internal/workspace"
)

func TestCLIContextJSONContract(t *testing.T) {
	binary := buildCLI(t)
	root := filepath.Join(t.TempDir(), "example")
	for _, path := range []string{"knowledge/product", "knowledge/specs", "knowledge/decisions", "knowledge/policies", "knowledge/runs", "app", "app/sub"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(path)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"name":"example","version":3,"repositories":[{"name":"app"}]}`
	if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	root = canonicalCLIPath(t, root)
	before := snapshotTree(t, root)
	status, stdout, stderr := executeCLI(t, binary, filepath.Join(root, "app", "sub"), replaceEnvironment(portugueseTestEnvironment(), "PATH", t.TempDir()), "context", "--json")
	if status != 0 || stderr != "" || !strings.HasSuffix(stdout, "\n") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	expected := "{\n  \"schema_version\": 1,\n  \"status\": \"healthy\",\n  \"workspace\": {\n    \"name\": \"example\",\n    \"root\": " + strconv.Quote(root) + "\n  },\n  \"knowledge\": {\n    \"path\": " + strconv.Quote(filepath.Join(root, "knowledge")) + ",\n    \"product_path\": " + strconv.Quote(filepath.Join(root, "knowledge", "product")) + ",\n    \"specs_path\": " + strconv.Quote(filepath.Join(root, "knowledge", "specs")) + ",\n    \"decisions_path\": " + strconv.Quote(filepath.Join(root, "knowledge", "decisions")) + ",\n    \"policies_path\": " + strconv.Quote(filepath.Join(root, "knowledge", "policies")) + "\n  },\n  \"source\": {\n    \"path\": " + strconv.Quote(filepath.Join(root, "app")) + ",\n    \"inside_workspace\": true\n  },\n  \"repositories\": [\n    {\n      \"name\": \"app\",\n      \"path\": " + strconv.Quote(filepath.Join(root, "app")) + ",\n      \"inside_workspace\": true,\n      \"selected\": false\n    }\n  ],\n  \"workflow\": {\n    \"declared\": false,\n    \"state\": \"not-declared\"\n  },\n  \"problems\": []\n}\n"
	if stdout != expected {
		t.Fatalf("stdout = %q\nesperado = %q", stdout, expected)
	}
	_, repeated, _ := executeCLI(t, binary, root, nil, "context", "--json")
	if repeated != stdout {
		t.Fatalf("saída não determinística")
	}
	if after := snapshotTree(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("context alterou o workspace\nantes=%#v\ndepois=%#v", before, after)
	}
}

func TestCLIContextHumanHelpAndFailures(t *testing.T) {
	binary := buildCLI(t)
	root := filepath.Join(t.TempDir(), "example")
	for _, path := range []string{"knowledge/product", "knowledge/specs", "knowledge/decisions", "knowledge/policies", "knowledge/runs", "app"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(path)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "knowledge", "cerne.json"), []byte(`{"name":"example","version":3,"repositories":[{"name":"app"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	root = canonicalCLIPath(t, root)
	status, stdout, stderr := executeCLI(t, binary, root, nil, "context")
	expected := "Workspace: example\nStatus: saudável\nRoot: " + root + "\n\nKnowledge: " + filepath.Join(root, "knowledge") + "\nProduct: " + filepath.Join(root, "knowledge", "product") + "\nSpecs: " + filepath.Join(root, "knowledge", "specs") + "\nDecisions: " + filepath.Join(root, "knowledge", "decisions") + "\nPolicies: " + filepath.Join(root, "knowledge", "policies") + "\n\nRepositório app: " + filepath.Join(root, "app") + "\nLocalização: interno ao workspace\n\nWorkflow: não declarado\n"
	if status != 0 || stdout != expected || stderr != "" {
		t.Fatalf("status=%d\nstdout=%q\nstderr=%q", status, stdout, stderr)
	}

	status, stdout, stderr = executeCLI(t, binary, t.TempDir(), nil, "context", "--help")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "cerne context --json") || !strings.Contains(stdout, "Leitura estrutural exclusiva") {
		t.Fatalf("help: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}

	outside := t.TempDir()
	status, stdout, stderr = executeCLI(t, binary, outside, nil, "context", "--json")
	expectedJSON := "{\n  \"schema_version\": 1,\n  \"status\": \"invalid\",\n  \"source\": null,\n  \"problems\": [\n    {\n      \"code\": \"workspace-not-found\",\n      \"severity\": \"error\",\n      \"component\": \"workspace\"\n    }\n  ]\n}\n"
	if status != 1 || stdout != expectedJSON || stderr != "" {
		t.Fatalf("outside: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}

	status, stdout, stderr = executeCLI(t, binary, outside, nil, "context")
	if status != 1 || stderr != "" || !strings.HasSuffix(stdout, "✗ Workspace: não localizado\n  Correção: crie um workspace com cerne init <nome-do-projeto> ou restaure um com cerne restore <origem-knowledge>\n") {
		t.Fatalf("outside human: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}

	status, stdout, stderr = executeCLI(t, binary, outside, nil, "context", "--json", "extra")
	if status != 2 || stdout != "" || stderr != "erro: argumento inválido\nuso: cerne context [--json]\n" {
		t.Fatalf("usage: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func TestRenderContextColorOnTTY(t *testing.T) {
	f := withTerminal(t, true)
	t.Setenv("NO_COLOR", "")

	report := workspace.ContextReport{
		Status: workspace.Healthy,
		Workspace: &workspace.WorkspaceContext{
			Name: "example",
			Root: "/tmp/example",
		},
		Knowledge: &workspace.KnowledgeContext{
			Path:        "/tmp/example/knowledge",
			ProductPath: "/tmp/example/knowledge/product",
		},
		Repositories: []workspace.RepositoryContext{
			{Name: "app", Path: "/tmp/example/app", InsideWorkspace: true},
			{Name: "api", Path: "/tmp/api"},
		},
	}
	renderContext(f, report, localizer{language: localization.Default})

	content, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	output := string(content)
	for _, want := range []string{
		ansiBold + "example" + ansiReset,
		ansiBold + "Knowledge" + ansiReset,
		ansiBold + "app" + ansiReset,
		ansiBold + "api" + ansiReset,
		ansiDim + "Status" + ansiReset,
		ansiDim + "Root" + ansiReset,
	} {
		if !strings.Contains(output, want) {
			t.Errorf("output does not contain %q:\n%s", want, output)
		}
	}
}
