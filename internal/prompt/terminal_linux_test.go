package prompt

import (
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func openPTY(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	master := os.NewFile(uintptr(fd), "ptmx")
	if err = unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		master.Close()
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		master.Close()
		t.Fatal(err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR, 0)
	if err != nil {
		master.Close()
		t.Fatal(err)
	}
	return master, slave
}

func TestPTYRestoresTerminal(t *testing.T) {
	t.Setenv("TERM", "xterm")
	for _, tc := range []struct {
		name, input string
		signal      bool
		want        int
		cancel      bool
	}{
		{"enter", "\x1b[B\r", false, 1, false},
		{"ctrl c", "\x03", false, -1, true},
		{"sigterm", "", true, -1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			master, slave := openPTY(t)
			defer master.Close()
			defer slave.Close()
			old, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
			if err != nil {
				t.Fatal(err)
			}
			result := make(chan struct {
				n   int
				err error
			}, 1)
			go func() {
				n, e := New(slave, slave, false).Select("Choose", []Option{{Label: "one"}, {Label: "two"}}, 0, "invalid")
				result <- struct {
					n   int
					err error
				}{n, e}
			}()
			deadline := time.Now().Add(2 * time.Second)
			for {
				mode, e := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
				if e != nil {
					t.Fatal(e)
				}
				if mode.Lflag&unix.ICANON == 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("key mode not entered")
				}
				time.Sleep(time.Millisecond)
			}
			if tc.signal {
				if err = syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err = master.Write([]byte(tc.input)); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case got := <-result:
				if tc.cancel {
					if !errors.Is(got.err, ErrCancelled) {
						t.Fatalf("error = %v", got.err)
					}
				} else if got.err != nil || got.n != tc.want {
					t.Fatalf("result = %d, %v", got.n, got.err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("selection timed out")
			}
			now, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(now, old) {
				t.Fatal("terminal mode not restored")
			}
		})
	}
}

func TestPTYNextReaderGetsCompleteLine(t *testing.T) {
	t.Setenv("TERM", "xterm")
	master, slave := openPTY(t)
	defer master.Close()
	defer slave.Close()
	result := make(chan error, 1)
	go func() {
		_, err := New(slave, slave, false).Select("Choose", []Option{{Label: "one"}}, 0, "invalid")
		result <- err
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		mode, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
		if err != nil {
			t.Fatal(err)
		}
		if mode.Lflag&unix.ICANON == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("key mode not entered")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := master.Write([]byte("\r")); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("selection timed out")
	}
	if _, err := master.Write([]byte("passphrase\n")); err != nil {
		t.Fatal(err)
	}
	line := make(chan []byte, 1)
	go func() {
		buf := make([]byte, len("passphrase\n"))
		_, err := io.ReadFull(slave, buf)
		if err != nil {
			line <- nil
			return
		}
		line <- buf
	}()
	select {
	case got := <-line:
		if string(got) != "passphrase\n" {
			t.Fatalf("next reader got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("next reader lost input")
	}
}

func TestTerminalWidthAfterResize(t *testing.T) {
	master, slave := openPTY(t)
	defer master.Close()
	defer slave.Close()
	for _, width := range []uint16{20, 40} {
		if err := unix.IoctlSetWinsize(int(slave.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Col: width, Row: 24}); err != nil {
			t.Fatal(err)
		}
		if got := terminalWidth(slave); got != int(width) {
			t.Fatalf("width after resize = %d, want %d", got, width)
		}
	}
}

func TestSecretDoesNotEchoOnATerminal(t *testing.T) {
	master, slave := openPTY(t)
	defer master.Close()
	defer slave.Close()
	var out strings.Builder // wrapped stderr, not a file: the case that echoed the key
	done := make(chan string, 1)
	go func() {
		key, _ := New(slave, &out, false).Secret("key")
		done <- key
	}()
	time.Sleep(100 * time.Millisecond)
	if _, err := master.Write([]byte("top-secret\r")); err != nil {
		t.Fatal(err)
	}
	var key string
	select {
	case key = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("no answer")
	}
	slave.Close() // ends the master's reads once the echo, if any, is drained
	echoedCh := make(chan []byte, 1)
	go func() { data, _ := io.ReadAll(master); echoedCh <- data }()
	var echoed []byte
	select {
	case echoed = <-echoedCh:
	case <-time.After(2 * time.Second):
	}
	if key != "top-secret" || strings.Contains(string(echoed)+out.String(), "top-secret") {
		t.Fatalf("key=%q echoed=%q out=%q", key, echoed, out.String())
	}
}

// TestHideInputStopsTheEchoAndRestores (spec 045): the line still arrives whole at whoever reads the terminal.
func TestHideInputStopsTheEchoAndRestores(t *testing.T) {
	master, slave := openPTY(t)
	defer master.Close()
	defer slave.Close()
	before, _ := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
	restore, err := HideInput(slave)
	if err != nil {
		t.Fatal(err)
	}
	hidden, _ := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
	if hidden.Lflag&unix.ECHO != 0 || hidden.Lflag&unix.ICANON == 0 {
		t.Fatalf("flags %x", hidden.Lflag)
	}
	restore()
	if after, _ := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS); !reflect.DeepEqual(before, after) {
		t.Fatal("terminal mode not restored")
	}
}
