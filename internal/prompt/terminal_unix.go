//go:build linux || darwin

package prompt

import (
	"os"

	"golang.org/x/sys/unix"
)

func hideInput(in *os.File, get, set uint) (func(), error) {
	old, err := unix.IoctlGetTermios(int(in.Fd()), get)
	if err != nil {
		return nil, err
	}
	hidden := *old
	hidden.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(int(in.Fd()), set, &hidden); err != nil {
		return nil, err
	}
	return func() { _ = unix.IoctlSetTermios(int(in.Fd()), set, old) }, nil
}
