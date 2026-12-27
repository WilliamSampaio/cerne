package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

type signalController struct {
	mu         sync.Mutex
	cancel     context.CancelFunc
	done       chan struct{}
	stop       chan struct{}
	code       int
	interrupts int
	closeOnce  sync.Once
	input      chan os.Signal
}

func newSignalController(input chan os.Signal) *signalController {
	c := &signalController{done: make(chan struct{}), stop: make(chan struct{}), input: input}
	go func() {
		for {
			select {
			case sig := <-input:
				c.mu.Lock()
				if sig == syscall.SIGTERM {
					c.code = 143
				} else {
					c.interrupts++
					if c.interrupts >= 2 {
						c.code = 130
					}
				}
				if c.cancel != nil {
					c.cancel()
					c.cancel = nil
				}
				if c.code != 0 {
					c.closeOnce.Do(func() { close(c.done) })
				}
				c.mu.Unlock()
			case <-c.stop:
				return
			}
		}
	}()
	return c
}

func (c *signalController) Operation() context.Context {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		c.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.interrupts = 0 // only two in the same work, or after it, end the command
	return ctx
}

// Interrupt acts for the full screen, which reads the keys itself. With exit it is a Ctrl-C: the second one ends the
// command. Without, it is Esc: it cancels the work and never ends the command, however many times it is pressed.
func (c *signalController) Interrupt(exit bool) {
	if !exit {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.cancel != nil {
			c.cancel()
			c.cancel = nil
		}
		return
	}
	select {
	case c.input <- os.Interrupt:
	default: // two are already waiting
	}
}

func (c *signalController) Done() <-chan struct{} { return c.done }
func (c *signalController) ExitCode() int         { c.mu.Lock(); defer c.mu.Unlock(); return c.code }
func (c *signalController) Close() {
	close(c.stop)
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
	}
	c.mu.Unlock()
}

func processSignals() (*signalController, func()) {
	input := make(chan os.Signal, 2)
	signal.Notify(input, os.Interrupt, syscall.SIGTERM)
	controller := newSignalController(input)
	return controller, func() { signal.Stop(input); controller.Close() }
}
