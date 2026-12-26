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

func TestValidateKind(t *testing.T) {
	fact := []Claim{{Claim: "x is fast", Sources: []string{"https://example.com"}}}
	good := Delivery{Status: "completed", Dossier: &Dossier{Question: "q", Facts: fact}}
	if problems := ValidateKind(good, "dossier"); len(problems) != 0 {
		t.Fatal(problems)
	}
	cases := map[string]Delivery{
		"missing":        {Status: "completed"},
		"no source":      {Status: "completed", Dossier: &Dossier{Question: "q", Facts: []Claim{{Claim: "x"}}}},
		"recommendation": {Status: "completed", Dossier: &Dossier{Question: "q", Facts: fact, Recommendation: []byte(`"use x"`)}},
		"too large":      {Status: "completed", Dossier: &Dossier{Question: strings.Repeat("q", maxDossier), Facts: fact}},
	}
	for name, delivery := range cases {
		if len(ValidateKind(delivery, "dossier")) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
	if len(ValidateKind(Delivery{Status: "completed", Opinion: &Opinion{}}, "opinion")) == 0 {
		t.Error("opinion without recommendation accepted")
	}
	if len(ValidateKind(Delivery{Status: "completed", Opinion: &Opinion{Recommendation: strings.Repeat("x", maxOpinion)}}, "opinion")) == 0 {
		t.Error("opinion over the limit accepted")
	}
	if len(ValidateKind(Delivery{Status: "blocked"}, "opinion")) != 0 || len(ValidateKind(Delivery{Status: "completed"}, "")) != 0 {
		t.Error("only completed deliveries of a kind carry it")
	}
}
