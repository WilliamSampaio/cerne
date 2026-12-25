package tools

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var ErrOutside = errors.New("path outside workspace")

func Resolve(root, requested string) (string, error) {
	if filepath.IsAbs(requested) {
		return "", ErrOutside
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, requested)
	clean, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, clean)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrOutside
	}
	existing := clean
	for {
		info, err := os.Lstat(existing)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return "", ErrOutside
			}
			resolved, err := filepath.EvalSymlinks(existing)
			if err != nil {
				return "", err
			}
			rel, err = filepath.Rel(root, resolved)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return "", ErrOutside
			}
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			break
		}
		existing = parent
	}
	return clean, nil
}
