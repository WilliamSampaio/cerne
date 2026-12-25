package wsctx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("CERNE_WSCTX_CHILD") != "1" {
		os.Exit(m.Run())
	}
	if os.Getenv("CERNE_WSCTX_SLEEP") == "1" {
		time.Sleep(time.Second)
		os.Exit(0)
	}
	data, err := os.ReadFile(os.Getenv("CERNE_WSCTX_FIXTURE"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(string(data))
	if os.Getenv("CERNE_WSCTX_EXIT") == "1" {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestLoadContextFromJSON(t *testing.T) {
	for _, tc := range []struct {
		fixture, repo, mode, cwd, warning string
		wantErr                           error
	}{
		{"missing", "", "generic", "/work/current", "", nil},
		{"invalid", "", "generic", "/work/current", "manifest-invalid", nil},
		{"empty", "", "workspace", "/work/root", "", nil},
		{"single", "", "workspace", "/work/root/app", "", nil},
		{"multiple", "", "workspace", "/work/root", "", nil},
		{"multiple", "api", "workspace", "/work/root/api", "", nil},
		{"multiple", "unknown", "", "", "", ErrRepoUnknown},
		{"missing", "api", "", "", "", ErrNoWorkspace},
	} {
		t.Run(tc.fixture+"/"+tc.repo, func(t *testing.T) {
			cwd := t.TempDir()
			t.Setenv("CERNE_WSCTX_CHILD", "1")
			fixture, err := filepath.Abs(filepath.Join("testdata", tc.fixture+".json"))
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("CERNE_WSCTX_FIXTURE", fixture)
			if tc.fixture == "invalid" {
				t.Setenv("CERNE_WSCTX_EXIT", "1")
			}
			binary, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			result, err := LoadExecutable(context.Background(), binary, cwd, tc.repo)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err=%v want=%v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			wantCWD := tc.cwd
			if wantCWD == "/work/current" {
				wantCWD = cwd
			}
			if result.Mode != tc.mode || result.CWD != wantCWD || !strings.Contains(result.Warning, tc.warning) {
				t.Fatalf("result=%#v", result)
			}
			if tc.mode == "workspace" && (result.WorkspaceName != "example" || result.KnowledgePaths["specs"] != "/work/root/knowledge/specs") {
				t.Fatalf("metadata=%#v", result)
			}
		})
	}
}

func TestLoadContextBadJSONAndTimeout(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CERNE_WSCTX_CHILD", "1")
	fixture, err := filepath.Abs(filepath.Join("testdata", "bad.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CERNE_WSCTX_FIXTURE", fixture)
	cwd := t.TempDir()
	result, err := LoadExecutable(context.Background(), binary, cwd, "")
	if err != nil || result.Mode != "generic" || result.Warning == "" {
		t.Fatalf("bad JSON result=%#v err=%v", result, err)
	}
	t.Setenv("CERNE_WSCTX_SLEEP", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	result, err = LoadExecutable(ctx, binary, cwd, "")
	if err != nil || result.Mode != "generic" || result.Warning == "" {
		t.Fatalf("timeout result=%#v err=%v", result, err)
	}
}
