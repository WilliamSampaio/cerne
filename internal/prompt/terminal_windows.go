package prompt

import (
	"golang.org/x/sys/windows"
	"os"
)

func terminalWindows() bool { return true }
func keyMode(in, out *os.File) (func(), int, error) {
	ih, oh := windows.Handle(in.Fd()), windows.Handle(out.Fd())
	var im, om uint32
	if err := windows.GetConsoleMode(ih, &im); err != nil {
		return nil, 0, err
	}
	if err := windows.GetConsoleMode(oh, &om); err != nil {
		return nil, 0, err
	}
	input := im | windows.ENABLE_VIRTUAL_TERMINAL_INPUT
	input &^= windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT
	if err := windows.SetConsoleMode(ih, input); err != nil {
		return nil, 0, err
	}
	output := om | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if err := windows.SetConsoleMode(oh, output); err != nil {
		_ = windows.SetConsoleMode(ih, im)
		return nil, 0, err
	}
	return func() { _ = windows.SetConsoleMode(ih, im); _ = windows.SetConsoleMode(oh, om) }, terminalWidth(out), nil
}

// HideInput turns the echo of in off and keeps its line editing, for a reader that already owns the input.
func HideInput(in *os.File) (restore func(), err error) {
	handle := windows.Handle(in.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return nil, err
	}
	if err := windows.SetConsoleMode(handle, mode&^windows.ENABLE_ECHO_INPUT); err != nil {
		return nil, err
	}
	return func() { _ = windows.SetConsoleMode(handle, mode) }, nil
}

func terminalWidth(out *os.File) int {
	var info windows.ConsoleScreenBufferInfo
	if windows.GetConsoleScreenBufferInfo(windows.Handle(out.Fd()), &info) == nil && info.Window.Right >= info.Window.Left {
		return int(info.Window.Right - info.Window.Left + 1)
	}
	return 80
}
