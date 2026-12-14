// Package privatefile grava arquivos da máquina do usuário em ~/.cerne, com acesso restrito a ele e
// substituição atômica.
package privatefile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Validate confirma que path existe, é do tipo esperado, pertence ao usuário e não é link simbólico.
func Validate(path string, directory bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || directory != info.IsDir() {
		return fmt.Errorf("unsafe path %q", path)
	}
	return validateUserPath(path, directory)
}

// EnsureDir cria path, se preciso, e restringe seu acesso ao usuário.
func EnsureDir(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		return secureUserPath(path, true)
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("unsafe path %q", path)
	}
	return secureUserPath(path, true)
}

// Write substitui path por data. Em falha, o arquivo anterior permanece intacto.
func Write(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".cerne-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := secureUserPath(tempPath, false); err != nil {
		return err
	}
	if err := Replace(tempPath, path); err != nil {
		return err
	}
	return secureUserPath(path, false)
}
