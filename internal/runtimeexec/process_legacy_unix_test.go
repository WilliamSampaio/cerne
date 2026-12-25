//go:build !windows

package runtimeexec

import (
	"os"
	"syscall"
)

type processInfo struct {
	pid, parent int
	start       uint64
	state       byte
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
