//go:build !windows

package main

import (
	"os"
	"syscall"
	"testing"
)

func TestSignalsCancelCurrentOperationAndThenExit(t *testing.T) {
	signals := make(chan os.Signal, 2)
	controller := newSignalController(signals)
	defer controller.Close()
	operation := controller.Operation()
	signals <- os.Interrupt
	<-operation.Done()
	if controller.ExitCode() != 0 {
		t.Fatalf("first interrupt exited: %d", controller.ExitCode())
	}
	signals <- os.Interrupt
	<-controller.Done()
	if controller.ExitCode() != 130 {
		t.Fatalf("second interrupt: %d", controller.ExitCode())
	}
}

func TestSignalTermExits143(t *testing.T) {
	signals := make(chan os.Signal, 1)
	controller := newSignalController(signals)
	defer controller.Close()
	signals <- syscall.SIGTERM
	<-controller.Done()
	if controller.ExitCode() != 143 {
		t.Fatal(controller.ExitCode())
	}
}
