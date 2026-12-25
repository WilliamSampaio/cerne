// Package origin reads the files of a definition origin (project, user) safely: a file must stay inside its folder,
// also through links, and stay under a size limit. Roles and teams share it.
package origin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrOutside  = errors.New("file points outside its origin folder")
	ErrTooLarge = errors.New("file is too large")
)

// File is one definition file found in a folder, with its content or the reason it could not be read.
type File struct {
	Name, Path string
	Data       []byte
	Err        error
}

// Files lists the files with this extension in dir, in name order. A missing folder has no files.
func Files(dir, extension string, maxSize int64) []File {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var files []File
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), extension) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := read(dir, path, maxSize)
		files = append(files, File{Name: strings.TrimSuffix(entry.Name(), extension), Path: path, Data: data, Err: err})
	}
	return files
}

func read(dir, path string, maxSize int64) ([]byte, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	if rel, err := filepath.Rel(root, resolved); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, ErrOutside
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxSize {
		return nil, ErrTooLarge
	}
	return os.ReadFile(resolved)
}
