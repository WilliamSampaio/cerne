//go:build linux

package runtimeexec

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func listProcesses() ([]processInfo, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var processes []processInfo
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		if process, err := processByPID(pid); err == nil {
			processes = append(processes, process)
		}
	}
	return processes, nil
}

func processByPID(pid int) (processInfo, error) {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return processInfo{}, err
	}
	// comm pode conter espaços e parênteses; os campos numéricos começam após o último ')'.
	end := strings.LastIndexByte(string(data), ')')
	if end < 0 {
		return processInfo{}, strconv.ErrSyntax
	}
	fields := strings.Fields(string(data[end+1:]))
	if len(fields) < 20 {
		return processInfo{}, strconv.ErrSyntax
	}
	parent, err := strconv.Atoi(fields[1])
	if err != nil {
		return processInfo{}, err
	}
	start, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return processInfo{}, err
	}
	return processInfo{pid: pid, parent: parent, start: start, state: fields[0][0]}, nil
}
