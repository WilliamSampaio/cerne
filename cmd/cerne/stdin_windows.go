package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// terminalInput distingue um console de outros dispositivos de caractere, como NUL.
func terminalInput(file *os.File) bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(file.Fd()), &mode) == nil
}
