package prompt

import (
	"golang.org/x/sys/unix"
	"os"
)

func terminalWindows() bool { return false }
func keyMode(in, out *os.File) (func(), int, error) {
	old, err := unix.IoctlGetTermios(int(in.Fd()), unix.TCGETS)
	if err != nil {
		return nil, 0, err
	}
	if _, err = unix.IoctlGetTermios(int(out.Fd()), unix.TCGETS); err != nil {
		return nil, 0, err
	}
	raw := *old
	raw.Lflag &^= unix.ECHO | unix.ICANON | unix.ISIG | unix.IEXTEN
	raw.Iflag &^= unix.IXON | unix.ICRNL
	raw.Cc[unix.VMIN] = 1
	raw.Cc[unix.VTIME] = 0
	if err = unix.IoctlSetTermios(int(in.Fd()), unix.TCSETS, &raw); err != nil {
		return nil, 0, err
	}
	return func() { _ = unix.IoctlSetTermios(int(in.Fd()), unix.TCSETS, old) }, terminalWidth(out), nil
}

// HideInput turns the echo of in off and keeps its line editing, for a reader that already owns the input.
func HideInput(in *os.File) (restore func(), err error) {
	return hideInput(in, unix.TCGETS, unix.TCSETS)
}

func terminalWidth(out *os.File) int {
	if size, err := unix.IoctlGetWinsize(int(out.Fd()), unix.TIOCGWINSZ); err == nil && size.Col > 0 {
		return int(size.Col)
	}
	return 80
}
