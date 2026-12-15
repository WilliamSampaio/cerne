//go:build !windows

package runtimeexec

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

type processInfo struct {
	pid, parent int
	start       uint64
	state       byte
}

// runTree executa command em um grupo próprio e encerra o que restar do grupo ao final.
func runTree(command *exec.Cmd) error {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var mu sync.Mutex
	tracked := make(map[int]processInfo)
	var cancelledAt time.Time
	var root processInfo
	collect := func() {
		for _, process := range descendants(root) {
			tracked[process.pid] = process
			signalProcess(process, syscall.SIGTERM)
		}
	}
	command.Cancel = func() error {
		mu.Lock()
		defer mu.Unlock()
		cancelledAt = time.Now()
		collect()
		err := syscall.Kill(-command.Process.Pid, syscall.SIGTERM)
		// O agente pode criar outro comando entre a primeira busca e a saída.
		collect()
		return err
	}
	if err := command.Start(); err != nil {
		return err
	}
	mu.Lock()
	root, _ = processByPID(command.Process.Pid)
	mu.Unlock()
	defer syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	err := command.Wait()
	mu.Lock()
	for _, process := range tracked {
		signalProcess(process, syscall.SIGKILL)
	}
	// SIGKILL é assíncrono; aguarda a saída sem ultrapassar o prazo já usado pelo WaitDelay.
	deadline := cancelledAt.Add(killDelay)
	for len(tracked) > 0 && time.Now().Before(deadline) {
		for pid, process := range tracked {
			current, err := processByPID(pid)
			if err != nil || current.start != process.start || current.state == 'Z' || current.state == 'X' {
				delete(tracked, pid)
			}
		}
		if len(tracked) > 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	mu.Unlock()
	return err
}

func descendants(root processInfo) []processInfo {
	if root.pid <= 1 {
		return nil
	}
	processes, err := listProcesses()
	if err != nil {
		return nil
	}
	children := make(map[int][]processInfo)
	rootFound := false
	for _, process := range processes {
		if process.pid == root.pid {
			if process.start != root.start {
				return nil
			}
			rootFound = true
		}
		children[process.parent] = append(children[process.parent], process)
	}
	if !rootFound {
		return nil
	}
	var found []processInfo
	queue := []int{root.pid}
	seen := map[int]bool{root.pid: true}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, child := range children[parent] {
			if child.pid <= 1 || child.pid == os.Getpid() || child.pid == os.Getppid() || seen[child.pid] {
				continue
			}
			seen[child.pid] = true
			found = append(found, child)
			queue = append(queue, child.pid)
		}
	}
	return found
}

func signalProcess(process processInfo, signal syscall.Signal) {
	if process.pid <= 1 || process.pid == os.Getpid() || process.pid == os.Getppid() {
		return
	}
	current, err := processByPID(process.pid)
	if err == nil && current.start == process.start {
		if group, err := syscall.Getpgid(process.pid); err != nil || group == syscall.Getpgrp() {
			return
		}
		_ = syscall.Kill(process.pid, signal)
	}
}
