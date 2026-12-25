// Package filelock provides process-wide advisory locks on private files.
package filelock

import (
	"errors"
	"os"
	"time"
)

var ErrLocked = errors.New("locked")

// Lock acquires an advisory lock. A zero wait fails immediately when busy.
// A positive wait retries until that duration elapses.
func Lock(path string, exclusive bool, wait time.Duration) (func(), error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		err = lockFile(file, exclusive)
		if err == nil {
			return func() { file.Close() }, nil
		}
		if !errors.Is(err, ErrLocked) || wait <= 0 || !time.Now().Before(deadline) {
			file.Close()
			return nil, err
		}
		delay := time.Until(deadline)
		if delay > 10*time.Millisecond {
			delay = 10 * time.Millisecond
		}
		time.Sleep(delay)
	}
}
