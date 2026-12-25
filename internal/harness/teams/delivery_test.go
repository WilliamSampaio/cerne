package teams

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidateDelivery(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "x.go"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(os.TempDir(), filepath.Join(root, "out")); err != nil {
			t.Fatal(err)
		}
	}
	good := Delivery{Status: "completed", Summary: "done", Artifacts: []string{"x.go", "https://example.com/pr/1"}, Evidence: []string{"criterion 1: go test passes"}}
	if problems := Validate(good, 1, root); len(problems) != 0 {
		t.Fatalf("good delivery: %v", problems)
	}
	cases := map[string]Delivery{
		"status":   {Status: "done", Summary: "s"},
		"summary":  {Status: "failed", Summary: " "},
		"evidence": {Status: "completed", Summary: "s"},
		"exist":    {Status: "returned", Summary: "s", Artifacts: []string{"missing.go"}},
		"..":       {Status: "returned", Summary: "s", Artifacts: []string{"sub/../x.go"}},
		"outside":  {Status: "returned", Summary: "s", Artifacts: []string{"/etc/passwd"}},
	}
	if runtime.GOOS != "windows" {
		cases["outside"] = Delivery{Status: "returned", Summary: "s", Artifacts: []string{"out/anything"}}
	}
	for want, delivery := range cases {
		problems := Validate(delivery, 1, root)
		if len(problems) != 1 || !strings.Contains(problems[0], want) {
			t.Errorf("%s: %v", want, problems)
		}
	}
	if problems := Validate(Delivery{Status: "blocked", Summary: "waiting"}, 3, root); len(problems) != 0 {
		t.Fatalf("blocked needs no evidence: %v", problems)
	}
}
