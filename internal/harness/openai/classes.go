package openai

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

// ModelClasses are the classes a role can name (spec 036, FR-017).
var ModelClasses = []string{"small", "default", "large"}

// Classes returns the model bound to each class; an unbound class is "". The spec 035 default-model file
// still counts as the default class.
func (s Store) Classes() map[string]string {
	classes := map[string]string{"small": "", "default": "", "large": ""}
	data, _ := os.ReadFile(filepath.Join(s.Root, "models.json"))
	_ = json.Unmarshal(data, &classes)
	if classes["default"] == "" {
		legacy, _ := os.ReadFile(filepath.Join(s.Root, "default-model"))
		classes["default"] = strings.TrimSpace(string(legacy))
	}
	return classes
}

// SetClass binds a class to a model.
func (s Store) SetClass(class, slug string) error {
	classes := s.Classes()
	if _, ok := classes[class]; !ok {
		return fmt.Errorf("unknown model class %q", class)
	}
	classes[class] = slug
	if err := s.ensure(); err != nil {
		return err
	}
	data, err := json.Marshal(classes)
	if err != nil {
		return err
	}
	if err := privatefile.Write(filepath.Join(s.Root, "models.json"), data); err != nil {
		return err
	}
	if class == "default" {
		_ = os.Remove(filepath.Join(s.Root, "default-model")) // models.json now holds it
	}
	return nil
}
