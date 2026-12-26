// Package providers knows the model providers reached with an API key and where their keys live (spec 040).
package providers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

const (
	Chat      = "chat"      // OpenAI-compatible Chat Completions
	Anthropic = "anthropic" // Anthropic Messages
)

type Provider struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	BaseURL string `json:"base_url"`
	Env     string `json:"-"`
	Builtin bool   `json:"-"`
}

var builtin = []Provider{
	{Name: "anthropic", Kind: Anthropic, Env: "ANTHROPIC_API_KEY", Builtin: true},
	{Name: "nvidia", Kind: Chat, BaseURL: "https://integrate.api.nvidia.com/v1", Env: "NVIDIA_API_KEY", Builtin: true},
}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Store reads and writes ~/.cerne/agent/providers.json and ~/.cerne/agent/keys/NAME.
type Store struct {
	Root   string
	Getenv func(string) string
}

func NewStore(home string) Store {
	return Store{Root: filepath.Join(home, ".cerne", "agent"), Getenv: os.Getenv}
}

func ValidName(name string) error {
	if !namePattern.MatchString(name) || name == "chatgpt" || name == "openai" {
		return fmt.Errorf("invalid provider name %q", name)
	}
	return nil
}

// ValidBase accepts https, and http only on this machine.
func ValidBase(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("invalid base URL")
	}
	if u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1") {
		return nil
	}
	return fmt.Errorf("base URL must use https (http only for localhost or 127.0.0.1)")
}

// Custom describes a provider the user adds by base URL.
func Custom(name, base string) Provider {
	return Provider{Name: name, Kind: Chat, BaseURL: base, Env: envName(name)}
}

func envName(name string) string {
	return "CERNE_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_")) + "_API_KEY"
}

func (s Store) custom() ([]Provider, error) {
	data, err := os.ReadFile(filepath.Join(s.Root, "providers.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var file struct {
		Providers []Provider `json:"providers"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("providers.json: %w", err)
	}
	for i := range file.Providers {
		file.Providers[i].Kind, file.Providers[i].Env = Chat, envName(file.Providers[i].Name)
	}
	return file.Providers, nil
}

// List gives the built-in providers and the ones the user added.
func (s Store) List() ([]Provider, error) {
	custom, err := s.custom()
	return append(slices.Clone(builtin), custom...), err
}

func (s Store) Find(name string) (Provider, bool, error) {
	all, err := s.List()
	for _, p := range all {
		if p.Name == name {
			return p, true, err
		}
	}
	return Provider{}, false, err
}

func (s Store) keyPath(name string) string { return filepath.Join(s.Root, "keys", name) }

// Key gives the key: the environment variable when not empty, else the saved file.
// saved reports that a key file exists (it may be empty for anthropic: use the SDK's own credentials).
func (s Store) Key(p Provider) (key string, saved bool) {
	if value := strings.TrimSpace(s.Getenv(p.Env)); value != "" {
		return value, false
	}
	data, err := os.ReadFile(s.keyPath(p.Name))
	return strings.TrimSpace(string(data)), err == nil
}

// Connected tells whether the provider has a key in the environment or saved.
func (s Store) Connected(p Provider) bool {
	key, saved := s.Key(p)
	return key != "" || saved
}

func (s Store) ensure(dirs ...string) error {
	for _, path := range append([]string{filepath.Dir(s.Root), s.Root}, dirs...) {
		if err := privatefile.EnsureDir(path); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) SaveKey(name, key string) error {
	if err := s.ensure(filepath.Join(s.Root, "keys")); err != nil {
		return err
	}
	return privatefile.Write(s.keyPath(name), []byte(key))
}

// Add saves a custom provider, replacing one with the same name.
func (s Store) Add(p Provider) error {
	custom, err := s.custom()
	if err != nil {
		return err
	}
	custom = slices.DeleteFunc(custom, func(c Provider) bool { return c.Name == p.Name })
	return s.writeCustom(append(custom, Provider{Name: p.Name, Kind: Chat, BaseURL: p.BaseURL}))
}

func (s Store) writeCustom(list []Provider) error {
	if err := s.ensure(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(map[string]any{"providers": list}, "", "  ")
	if err != nil {
		return err
	}
	return privatefile.Write(filepath.Join(s.Root, "providers.json"), append(data, '\n'))
}

// Remove deletes what Cerne saved for the provider; false when there was nothing.
func (s Store) Remove(name string) (bool, error) {
	removed := false
	if err := os.Remove(s.keyPath(name)); err == nil {
		removed = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	custom, err := s.custom()
	if err != nil {
		return removed, err
	}
	kept := slices.DeleteFunc(slices.Clone(custom), func(c Provider) bool { return c.Name == name })
	if len(kept) != len(custom) {
		removed = true
		return removed, s.writeCustom(kept)
	}
	return removed, nil
}
