package agent

import (
	"strings"
	"testing"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/tools"
)

func TestEffectiveAccessIsTheLowest(t *testing.T) {
	for _, c := range []struct {
		levels []string
		want   string
	}{
		{[]string{"write", "run", "write"}, "run"},
		{[]string{"write", "write", ""}, "write"},
		{[]string{"run", "write", "read"}, "read"},
		{[]string{"read", "write", "write"}, "read"},
	} {
		if got := EffectiveAccess(c.levels...); got != c.want {
			t.Errorf("%v = %s, want %s", c.levels, got, c.want)
		}
	}
}

func TestRegistryOffersToolsByAccess(t *testing.T) {
	want := map[string]string{"read": "read_file list_files search", "run": "read_file list_files search shell", "write": "read_file list_files search edit_file shell"}
	for access, names := range want {
		var got []string
		for _, tool := range (tools.Registry{Access: access}).Definitions() {
			got = append(got, tool.Name)
		}
		if joined := strings.Join(got, " "); joined != names {
			t.Errorf("%s offers %s, want %s", access, joined, names)
		}
	}
	registry := &tools.Registry{Root: t.TempDir(), Access: "run"}
	if _, err := registry.ExecuteApproved(t.Context(), "edit_file", []byte(`{"path":"a","old_text":"","new_text":"x"}`)); err == nil {
		t.Fatal("run access edited a file")
	}
}

func TestLoopRefusesToolsItDidNotOffer(t *testing.T) {
	model := fake.New(nil, []fake.Step{
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "1", Name: "edit_file", Arguments: []byte(`{}`)}, {Type: conn.ToolCallDone, CallID: "2", Name: "rm_rf", Arguments: []byte(`{}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Events: []conn.Event{{Type: conn.Final, Status: conn.Completed}}},
	})
	loop := Loop{Connection: model, Model: "test", MaxSteps: 3, Tools: []conn.Tool{{Name: "read_file"}},
		Authorize: func(string, []byte) (string, string) { return "approved", "user" },
		Execute:   func(name string, _ []byte) (string, error) { t.Fatalf("%s executed", name); return "", nil }}
	result, err := loop.Run(t.Context(), "go")
	if err != nil || result.Rejected != 2 {
		t.Fatalf("%+v %v", result, err)
	}
}
