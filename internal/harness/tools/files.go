package tools

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const maxReadBytes = 256 << 10

func ReadFile(root, name string, offset, limit int) (string, error) {
	text, _, err := ReadFileWithHash(root, name, offset, limit)
	return text, err
}

func ReadFileWithHash(root, name string, offset, limit int) (string, string, error) {
	return readFileWithHash(root, "", name, offset, limit)
}

func readFileWithHash(root, readRoot, name string, offset, limit int) (string, string, error) {
	path, err := ResolveRead(root, readRoot, name)
	if err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", "", errors.New("binary file")
	}
	lines := strings.SplitAfter(string(data), "\n")
	if len(data) > maxReadBytes || len(lines) > 2001 {
		return "", "", errors.New("file too large")
	}
	if offset < 0 || limit < 0 {
		return "", "", errors.New("invalid range")
	}
	if offset >= len(lines) {
		return "", FileHash(data), nil
	}
	end := len(lines)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return strings.Join(lines[offset:end], ""), FileHash(data), nil
}
func ListFiles(root, pattern string) ([]string, error) {
	return listFiles(root, "", pattern)
}

// listFiles lists under root; a glob whose fixed start leaves root, such as ../knowledge/**, lists that folder when
// it stays inside readRoot, and gives paths relative to root.
func listFiles(root, readRoot, pattern string) ([]string, error) {
	pattern = filepath.ToSlash(pattern)
	if readRoot != "" && !strings.HasPrefix(pattern, "/") {
		parts := strings.Split(pattern, "/")
		fixed := 0
		for fixed < len(parts)-1 && !strings.ContainsAny(parts[fixed], "*?[") {
			fixed++
		}
		if prefix := strings.Join(parts[:fixed], "/"); slices.Contains(parts[:fixed], "..") {
			dir, err := ResolveRead(root, readRoot, prefix)
			if err != nil {
				return nil, fmt.Errorf("glob %q points outside the workspace; only files inside it can be listed or searched", pattern)
			}
			found, err := listFiles(dir, "", strings.Join(parts[fixed:], "/"))
			for i := range found {
				found[i] = filepath.Join(filepath.FromSlash(prefix), found[i])
			}
			return found, err
		}
	}
	pattern = strings.TrimPrefix(pattern, "**/")
	if pattern == "" {
		pattern = "*" // The API sends every schema field in strict mode, so an unused glob arrives empty.
	}
	if strings.HasPrefix(pattern, "/") || slices.Contains(strings.Split(pattern, "/"), "..") {
		return nil, fmt.Errorf("glob %q points outside the working directory; only files inside it can be listed or searched", pattern)
	}
	out := []string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil // An unreadable folder is skipped instead of failing the whole listing.
		}
		rel, _ := filepath.Rel(root, path)
		if info.Mode()&os.ModeSymlink != 0 {
			return nil // A link may point outside the working directory (FR-021).
		}
		if info.IsDir() {
			if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
				return filepath.SkipDir
			}
			return nil
		}
		if matchGlob(pattern, filepath.ToSlash(rel)) {
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// matchGlob matches a path relative to the root: a pattern without / matches the file name anywhere; with /, the
// whole path, where dir/** stands for everything under dir and dir/**/*.go for every .go file under it.
func matchGlob(pattern, rel string) bool {
	if !strings.Contains(pattern, "/") {
		ok, _ := path.Match(pattern, path.Base(rel))
		return ok
	}
	if prefix, rest, deep := strings.Cut(pattern, "**"); deep {
		if !strings.HasPrefix(rel, prefix) {
			return false
		}
		rest = strings.TrimPrefix(rest, "/")
		ok, _ := path.Match(rest, path.Base(rel))
		return rest == "" || ok
	}
	ok, _ := path.Match(pattern, rel)
	return ok
}

type Match struct {
	Path string
	Line int
	Text string
}

func Search(root, expression, pattern string) ([]Match, error) {
	return search(root, "", expression, pattern)
}

func search(root, readRoot, expression, pattern string) ([]Match, error) {
	re, err := regexp.Compile(expression)
	if err != nil {
		return nil, err
	}
	files, err := listFiles(root, readRoot, pattern)
	if err != nil {
		return nil, err
	}
	var matches []Match
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		for line, text := range strings.Split(string(data), "\n") {
			if re.MatchString(text) {
				matches = append(matches, Match{Path: name, Line: line + 1, Text: text})
				if len(matches) >= 200 {
					return matches, nil
				}
			}
		}
	}
	return matches, nil
}
func FileHash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func EditFile(root, name, old, new, expectedHash string) error {
	path, err := Resolve(root, name)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if old != "" {
			return errors.New("file changed")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		data = []byte{}
	} else if err != nil {
		return err
	}
	if FileHash(data) != expectedHash && !(len(data) == 0 && expectedHash == FileHash(nil)) {
		return errors.New("file changed")
	}
	if old == "" {
		if len(data) > 0 {
			return errors.New("empty edit")
		}
	} else if strings.Count(string(data), old) != 1 {
		return errors.New("edit text must occur once")
	}
	updated := []byte(strings.Replace(string(data), old, new, 1))
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".cerne-edit-")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(updated); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return privatefile.Replace(tmpPath, path)
}
