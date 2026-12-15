//go:build !linux && !darwin && !windows

package runtimeexec

import "errors"

func listProcesses() ([]processInfo, error) { return nil, errors.New("processos indisponíveis") }
func processByPID(int) (processInfo, error) {
	return processInfo{}, errors.New("processo indisponível")
}
