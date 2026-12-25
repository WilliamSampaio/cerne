package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// terminalInput distingue um terminal de outros dispositivos de caractere, como /dev/null.
func terminalInput(file *os.File) bool {
	_, err := unix.IoctlGetTermios(int(file.Fd()), unix.TIOCGETA)
	return err == nil
}

// ansiOutput says whether escape sequences can redraw text on this file.
func ansiOutput(file *os.File) bool { return terminalInput(file) && os.Getenv("TERM") != "dumb" }
