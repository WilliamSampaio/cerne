package tools

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const maxReadBytes = 256 << 10

func ReadFile(root, name string, offset, limit int) (string, error) {
	text, _, err := ReadFileWithHash(root, name, offset, limit)
	return text, err
}

func ReadFileWithHash(root, name string, offset, limit int) (string, string, error) {
	path, err := Resolve(root, name)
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
	pattern = strings.TrimPrefix(pattern, "**/")
	if pattern == "" {
		pattern = "*" // The API sends every schema field in strict mode, so an unused glob arrives empty.
	}
	var out []string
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
		ok, _ := filepath.Match(pattern, filepath.Base(rel))
		if ok {
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type Match struct {
	Path string
	Line int
	Text string
}

func Search(root, expression, pattern string) ([]Match, error) {
	re, err := regexp.Compile(expression)
	if err != nil {
		return nil, err
	}
	files, err := ListFiles(root, pattern)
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
