package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestHarnessHasNoWorkspaceOrRuntimeImports(t *testing.T) {
	root := filepath.Clean("..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, item := range parsed.Imports {
			name, _ := strconv.Unquote(item.Path.Value)
			for _, forbidden := range []string{"/internal/workspace", "/internal/delegation", "/internal/runtimeexec", "/cmd/"} {
				if strings.Contains(name, forbidden) {
					t.Errorf("%s imports %s", path, name)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
