//go:build !windows

package runtimeexec

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestUnixProcessHelper(t *testing.T) {
	mode := os.Getenv("CERNE_TEST_PROCESS")
	if mode == "" {
		return
	}
	if mode == "agent" {
		for _, kind := range []string{"normal", "ignore"} {
			child := exec.Command(os.Args[0], "-test.run=^TestUnixProcessHelper$")
			child.Env = append(os.Environ(), "CERNE_TEST_PROCESS="+kind)
			child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			if err := child.Start(); err != nil {
				os.Exit(2)
			}
		}
		for {
			time.Sleep(time.Minute)
		}
	}
	if mode == "ignore" {
		signal.Ignore(syscall.SIGTERM)
	}
	marker := filepath.Join(os.Getenv("CERNE_TEST_MARKERS"), mode)
	_ = os.WriteFile(marker, []byte(strconv.Itoa(os.Getpid())), 0o600)
	for {
		_ = os.Chtimes(marker, time.Now(), time.Now())
		time.Sleep(20 * time.Millisecond)
	}
}

func TestCancellationStopsDetachedDescendants(t *testing.T) {
	for _, test := range []struct {
		name string
	}{
		{"cancelamento"},
		{"tempo esgotado"},
	} {
		t.Run(test.name, func(t *testing.T) {
			markers := t.TempDir()
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			unrelated := exec.Command(self, "-test.run=^TestUnixProcessHelper$")
			unrelated.Env = append(os.Environ(), "CERNE_TEST_PROCESS=unrelated", "CERNE_TEST_MARKERS="+markers)
			if err := unrelated.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = unrelated.Process.Kill(); _ = unrelated.Wait() }()
			for _, name := range []string{"unrelated"} {
				waitMarker(t, filepath.Join(markers, name))
			}
			t.Setenv("CERNE_TEST_PROCESS", "agent")
			t.Setenv("CERNE_TEST_MARKERS", markers)
			ctx, cancel := context.WithCancel(context.Background())
			if test.name == "tempo esgotado" {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), time.Second)
			}
			defer cancel()
			done := make(chan error, 1)
			repository := t.TempDir()
			go func() {
				_, err := Run(ctx, "mine", []string{self, "-test.run=^TestUnixProcessHelper$"}, Request{Repository: repository})
				done <- err
			}()
			pids := map[string]processInfo{}
			for _, name := range []string{"normal", "ignore"} {
				path := filepath.Join(markers, name)
				waitMarker(t, path)
				data, _ := os.ReadFile(path)
				pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
				process, err := processByPID(pid)
				if err != nil {
					t.Fatal(err)
				}
				pids[name] = process
			}
			defer func() {
				for _, process := range pids {
					signalProcess(process, syscall.SIGKILL)
				}
			}()
			if test.name == "cancelamento" {
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, ctx.Err()) {
					t.Fatalf("erro = %v", err)
				}
			case <-time.After(8 * time.Second):
				t.Fatal("execução não terminou")
			}
			for name, process := range pids {
				if processAlive(process.pid) {
					t.Errorf("filho %s continuou vivo", name)
				}
			}
			if !processAlive(unrelated.Process.Pid) {
				t.Error("processo não relacionado foi encerrado")
			}
		})
	}
}

func waitMarker(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("processo não iniciou: %s", path)
}

func TestWaitMarkerWaitsForContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marker")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = os.WriteFile(path, []byte("123"), 0o600)
	}()
	waitMarker(t, path)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "123" {
		t.Fatalf("marcador = %q, %v", data, err)
	}
}

func processAlive(pid int) bool {
	process, err := processByPID(pid)
	return err == nil && process.state != 'Z' && process.state != 'X'
}
