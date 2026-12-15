//go:build darwin

package runtimeexec

import (
	"unsafe"

	"golang.org/x/sys/unix"
)

func listProcesses() ([]processInfo, error) {
	data, err := unix.SysctlRaw("kern.proc.all")
	if err != nil {
		return nil, err
	}
	size := int(unsafe.Sizeof(unix.KinfoProc{}))
	var processes []processInfo
	for offset := 0; offset+size <= len(data); offset += size {
		var info unix.KinfoProc
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&info)), size), data[offset:offset+size])
		processes = append(processes, processInfo{pid: int(info.Proc.P_pid), parent: int(info.Eproc.Ppid), start: startTime(info), state: state(info)})
	}
	return processes, nil
}

func processByPID(pid int) (processInfo, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return processInfo{}, err
	}
	return processInfo{pid: int(info.Proc.P_pid), parent: int(info.Eproc.Ppid), start: startTime(*info), state: state(*info)}, nil
}

func startTime(info unix.KinfoProc) uint64 {
	return uint64(info.Proc.P_starttime.Sec)*1_000_000 + uint64(info.Proc.P_starttime.Usec)
}

func state(info unix.KinfoProc) byte {
	if info.Proc.P_stat == 5 {
		return 'Z'
	}
	return 0
}
