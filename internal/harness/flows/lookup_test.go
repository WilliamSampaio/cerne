package flows

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/teams"
)

func TestLoadPrecedenceAndInvalid(t *testing.T) {
	project, user := t.TempDir(), t.TempDir()
	dir := filepath.Join(project, ".cerne", "flows")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "generic.yaml"), []byte("name: generic\nversion: 2.0.0\ndescription: mine\nwhen_to_use: w\nsteps:\n  a: {requires: research, deliverable: x}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte("name: other\n"), 0o644)
	os.WriteFile(filepath.Join(user, "generic.yaml"), []byte("name: generic\nversion: 3.0.0\ndescription: user\nwhen_to_use: w\nsteps:\n  a: {requires: research, deliverable: x}\n"), 0o644)
	set := Load(project, user)
	flow, ok := set.Find("generic")
	if !ok || flow.Origin != "project" || flow.Version != "2.0.0" {
		t.Fatalf("generic=%+v", flow)
	}
	if invalid, ok := set.Rejected("bad"); !ok || invalid.Code != "flow-name-mismatch" {
		t.Fatalf("invalid=%+v", set.Invalid)
	}
	if flow, _ := Load("", "").Find("generic"); flow.Origin != "builtin" {
		t.Fatalf("builtin=%+v", flow)
	}
}

func TestResolveBindings(t *testing.T) {
	flow, _ := Load("", "").Find("generic")
	set := teams.Set{Teams: []teams.Team{
		{Name: "explore", Capabilities: []string{"research"}},
		{Name: "plan", Capabilities: []string{"planning"}},
		{Name: "plan-b", Capabilities: []string{"planning"}},
		{Name: "implement-review", Capabilities: []string{"implementation"}},
	}}
	got := Resolve(flow, set, map[string]string{"research": "gone"})
	if !reflect.DeepEqual(got.Missing, []string{"review"}) || !reflect.DeepEqual(got.Choices["planning"], []string{"plan", "plan-b"}) || got.Teams["research"] != "explore" || len(got.Warnings) != 1 {
		t.Fatalf("%+v", got)
	}
	if got := Resolve(flow, set, map[string]string{"planning": "plan-b"}); got.Teams["planning"] != "plan-b" || len(got.Choices) != 0 {
		t.Fatalf("bound=%+v", got)
	}
	path := filepath.Join(t.TempDir(), "agent", "bindings.json")
	if err := WriteBindings(path, map[string]string{"writing": "docs"}); err != nil {
		t.Fatal(err)
	}
	if read, err := ReadBindings(path); err != nil || read["writing"] != "docs" {
		t.Fatalf("%v %v", read, err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("bindings mode %v", info.Mode())
	}
}

func TestGenericResolvesWithBuiltinsOnly(t *testing.T) {
	flow, _ := Load("", "").Find("generic")
	set := teams.Load("", "", func(string) bool { return true })
	got := Resolve(flow, set, nil)
	want := map[string]string{"research": "explore", "planning": "plan", "implementation": "implement-review", "review": "review"}
	if !reflect.DeepEqual(got.Teams, want) || len(got.Missing)+len(got.Choices) != 0 {
		t.Fatalf("%+v", got)
	}
}
