package delegation

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"

	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

var errLocked = errors.New("locked")

// lockWorkspace impede que uma escrita coincida com outro passo. Leituras podem coincidir entre si. O
// sistema libera a trava quando o processo termina, mesmo em uma queda.
func lockWorkspace(home, root string, exclusive bool) (func(), error) {
	directory := filepath.Join(home, ".cerne", "locks")
	for _, path := range []string{filepath.Dir(directory), directory} {
		if err := privatefile.EnsureDir(path); err != nil {
			return nil, err
		}
	}
	sum := sha256.Sum256([]byte(CanonicalRoot(root)))
	file, err := os.OpenFile(filepath.Join(directory, hex.EncodeToString(sum[:8])+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(file, exclusive); err != nil {
		file.Close()
		return nil, err
	}
	return func() { file.Close() }, nil
}
