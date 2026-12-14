package localization

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

const (
	ConfigUnsafe  = "config-unsafe"
	ConfigRead    = "config-read-failed"
	ConfigInvalid = "config-invalid"
	ConfigWrite   = "config-write-failed"
)

type Config struct {
	Language Language `json:"language"`
}

type ConfigFailure struct {
	Code string
	Err  error
}

func (failure ConfigFailure) Error() string {
	if failure.Err == nil {
		return failure.Code
	}
	return failure.Code + ": " + failure.Err.Error()
}

func (failure ConfigFailure) Unwrap() error { return failure.Err }

func Path(home string) string {
	return filepath.Join(home, ".cerne", "config.json")
}

func Load(home string) (Config, bool, error) {
	root := filepath.Join(home, ".cerne")
	if err := privatefile.Validate(root, true); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, false, nil
		}
		return Config{}, false, ConfigFailure{Code: ConfigUnsafe, Err: err}
	}
	path := Path(home)
	if err := privatefile.Validate(path, false); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, false, nil
		}
		return Config{}, false, ConfigFailure{Code: ConfigUnsafe, Err: err}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, false, ConfigFailure{Code: ConfigRead, Err: err}
	}
	config, err := decode(data)
	if err != nil {
		return Config{}, false, ConfigFailure{Code: ConfigInvalid, Err: err}
	}
	return config, true, nil
}

func Set(home string, language Language) error {
	if _, err := Parse(string(language)); err != nil {
		return err
	}
	root := filepath.Join(home, ".cerne")
	if err := privatefile.EnsureDir(root); err != nil {
		return ConfigFailure{Code: ConfigUnsafe, Err: err}
	}
	path := Path(home)
	if err := privatefile.Validate(path, false); err != nil && !errors.Is(err, os.ErrNotExist) {
		return ConfigFailure{Code: ConfigUnsafe, Err: err}
	}
	data, err := json.MarshalIndent(Config{Language: language}, "", "  ")
	if err != nil {
		return ConfigFailure{Code: ConfigWrite, Err: err}
	}
	if err := privatefile.Write(path, append(data, '\n')); err != nil {
		return ConfigFailure{Code: ConfigWrite, Err: err}
	}
	return nil
}

func Unset(home string) error {
	root := filepath.Join(home, ".cerne")
	if err := privatefile.Validate(root, true); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return ConfigFailure{Code: ConfigUnsafe, Err: err}
	}
	path := Path(home)
	if err := privatefile.Validate(path, false); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return ConfigFailure{Code: ConfigUnsafe, Err: err}
	}
	if err := os.Remove(path); err != nil {
		return ConfigFailure{Code: ConfigWrite, Err: err}
	}
	return nil
}

func decode(data []byte) (Config, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var config Config
	if err := decoder.Decode(&config); err != nil {
		return Config{}, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("extra JSON value")
		}
		return Config{}, err
	}
	if _, err := Parse(string(config.Language)); err != nil {
		return Config{}, err
	}
	return config, nil
}
