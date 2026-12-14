//go:build !windows

package privatefile

import "os"

// Replace troca targetPath por tempPath em uma única operação.
func Replace(tempPath, targetPath string) error {
	return os.Rename(tempPath, targetPath)
}
