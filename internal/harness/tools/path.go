package tools

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var ErrOutside = errors.New("path outside workspace")

// ResolveRead resolves a path for reading: relative to root, but it may leave root as long as it stays inside
// readRoot (the workspace root, spec 039). An empty readRoot means root.
func ResolveRead(root, readRoot, requested string) (string, error) {
	if readRoot == "" {
		return Resolve(root, requested)
	}
	if filepath.IsAbs(requested) {
		return Resolve(readRoot, requested)
	}
	base, err := filepath.Abs(readRoot)
	if err != nil {
		return "", err
	}
	from, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(base, filepath.Join(from, requested))
	if err != nil {
		return "", ErrOutside
	}
	return Resolve(base, rel)
}

// Resolve resolves a path that must stay inside root. Models often send the absolute path: it is taken when it is
// inside root, under the same checks.
func Resolve(root, requested string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target := requested
	if !filepath.IsAbs(requested) {
		target = filepath.Join(root, requested)
	}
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
