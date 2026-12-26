package providers

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestKeysProvidersAndValidation(t *testing.T) {
	env := map[string]string{}
	s := Store{Root: filepath.Join(t.TempDir(), ".cerne", "agent"), Getenv: func(k string) string { return env[k] }}
	nvidia, ok, err := s.Find("nvidia")
	if err != nil || !ok || s.Connected(nvidia) {
		t.Fatal(ok, err)
	}
	if err := s.SaveKey("nvidia", "saved"); err != nil {
		t.Fatal(err)
	}
	if key, _ := s.Key(nvidia); key != "saved" {
		t.Fatal(key)
	}
	env["NVIDIA_API_KEY"] = "fromenv"
	if key, _ := s.Key(nvidia); key != "fromenv" {
		t.Fatal(key)
	}
	if info, err := os.Stat(filepath.Join(s.Root, "keys", "nvidia")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
	if err := s.Add(Provider{Name: "my-llm", BaseURL: "http://127.0.0.1:8080/v1"}); err != nil {
		t.Fatal(err)
	}
	mine, ok, err := s.Find("my-llm")
	if err != nil || !ok || mine.Env != "CERNE_MY_LLM_API_KEY" || mine.Kind != Chat || mine.BaseURL != "http://127.0.0.1:8080/v1" {
		t.Fatalf("%#v %v %v", mine, ok, err)
	}
	if removed, err := s.Remove("my-llm"); err != nil || !removed {
		t.Fatal(removed, err)
	}
	if _, ok, _ := s.Find("my-llm"); ok {
		t.Fatal("still listed")
	}
	if removed, err := s.Remove("my-llm"); err != nil || removed {
		t.Fatal(removed, err)
	}
	for _, name := range []string{"chatgpt", "openai", "Bad", "-x", ""} {
		if ValidName(name) == nil {
			t.Error("accepted", name)
		}
	}
	for base, valid := range map[string]bool{"https://x.com/v1": true, "http://localhost:1/v1": true, "http://127.0.0.1:1": true, "http://example.com": false, "ftp://x": false, "nope": false} {
		if (ValidBase(base) == nil) != valid {
			t.Error(base)
		}
	}
}
