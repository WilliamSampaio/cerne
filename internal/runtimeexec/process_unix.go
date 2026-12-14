//go:build !windows

package runtimeexec

import (
	"os/exec"
	"syscall"
)

// runTree executa command em um grupo próprio e encerra o que restar do grupo ao final.
func runTree(command *exec.Cmd) error {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGTERM) }
	if err := command.Start(); err != nil {
		return err
	}
	defer syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	return command.Wait()
}
