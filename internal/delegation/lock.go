package delegation

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/filelock"
	"github.com/WilliamSampaio/cerne-cli/internal/privatefile"
)

var errLocked = filelock.ErrLocked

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
	return filelock.Lock(filepath.Join(directory, hex.EncodeToString(sum[:8])+".lock"), exclusive, 0*time.Second)
}
