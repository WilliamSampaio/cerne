package rolemodels

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"testing"
)

func TestSetKeepsTheOtherRolesAndIsPrivate(t *testing.T) {
	path := Path(t.TempDir())
	if got, err := Load(path); err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
	if err := Set(path, []string{"ceo", "explorer"}, Binding{"anthropic:x", "high"}); err != nil {
		t.Fatal(err)
	}
	if err := Set(path, []string{"explorer"}, Binding{"nvidia:y", DefaultEffort}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || len(got) != 2 || got["ceo"] != (Binding{"anthropic:x", "high"}) || got["explorer"] != (Binding{"nvidia:y", "default"}) {
		t.Fatalf("%v %v", got, err)
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info.Mode(), err)
	}
	if Set(path, []string{"ceo"}, Binding{"x", "huge"}) == nil {
		t.Fatal("unknown effort accepted")
	}
}

func TestConcurrentWritesLoseNothing(t *testing.T) {
	path := Path(t.TempDir())
	var wait sync.WaitGroup
	for i := range 10 {
		wait.Go(func() {
			if err := Set(path, []string{fmt.Sprint("role", i)}, Binding{"m", "low"}); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	if got, err := Load(path); err != nil || len(got) != 10 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestAnUnreadableFileIsNotOverwritten(t *testing.T) {
	for _, text := range []string{"{broken", `{"schema_version":2,"roles":{}}`, `{"schema_version":1,"roles":{"ceo":{"model":"m","effort":"huge"}}}`} {
		path := Path(t.TempDir())
		if err := Set(path, []string{"ceo"}, Binding{"m", "low"}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if Set(path, []string{"ceo"}, Binding{"m", "low"}) == nil {
			t.Fatalf("wrote over %s", text)
		}
		if data, _ := os.ReadFile(path); string(data) != text {
			t.Fatalf("file=%s", data)
		}
	}
}
