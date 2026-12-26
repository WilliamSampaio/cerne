package prompt

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSelectKeys(t *testing.T) {
	options := []Option{{Label: "one"}, {Label: "off", Disabled: true}, {Label: "three"}}
	cases := []struct {
		name, input string
		want        int
		cancel      bool
	}{
		{"down wraps disabled", "\x1b[B\r", 2, false},
		{"split arrow via single byte reader", "\x1bOA\r", 2, false},
		{"j wraps", "jj\r", 0, false},
		{"k wraps", "k\r", 2, false},
		{"home", "\x1b[H\r", 0, false},
		{"end", "\x1b[F\r", 2, false},
		{"digit disabled", "2\r", 0, false},
		{"digit enabled", "3\r", 2, false},
		{"escape", "\x1b", -1, true},
		{"ctrl c", "\x03", -1, true},
		{"ctrl d", "\x04", -1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			p := New(strings.NewReader(tc.input), &out, false)
			got, err := p.selectKeys(make(chan os.Signal), "choose", options, 0, 80)
			if tc.cancel {
				if !errors.Is(err, ErrCancelled) {
					t.Fatalf("error = %v", err)
				}
			} else if err != nil || got != tc.want {
				t.Fatalf("got %d, %v; want %d", got, err, tc.want)
			}
			if !strings.HasSuffix(out.String(), "\x1b[?25h") {
				t.Fatal("cursor hidden")
			}
		})
	}
}

func TestNumberAndConsecutiveQuestions(t *testing.T) {
	var out bytes.Buffer
	p := New(strings.NewReader("2\n3\n\n\nyes\n"), &out, true)
	options := []Option{{Label: "first"}, {Label: "disabled", Disabled: true}, {Label: "third"}}
	got, err := p.Select("Choose", options, 1, "Choose an available number")
	if err != nil || got != 2 {
		t.Fatalf("select = %d, %v", got, err)
	}
	n := 0
	value, err := p.Text("Name", "suggested", func(s string) error {
		n++
		if n == 1 {
			return errors.New("try again")
		}
		return nil
	})
	if err != nil || value != "suggested" || !strings.Contains(out.String(), "try again") {
		t.Fatalf("text = %q, %v", value, err)
	}
	yes, err := p.Confirm("Proceed?")
	if err != nil || !yes {
		t.Fatalf("confirm = %v, %v", yes, err)
	}
	if !strings.Contains(out.String(), "– disabled") {
		t.Fatal("disabled option missing")
	}
	if !strings.Contains(out.String(), "Choose an available number\n› ") {
		t.Fatal("invalid choice feedback missing before retry")
	}
}

func TestQuestionsLeaveRemainingInputForNextReader(t *testing.T) {
	in := strings.NewReader("1\nname\nyes\npassphrase\n")
	p := New(in, &bytes.Buffer{}, true)
	if got, err := p.Select("Choose", []Option{{Label: "one"}}, 0, "invalid"); err != nil || got != 0 {
		t.Fatalf("select = %d, %v", got, err)
	}
	if got, err := p.Text("Name", "", nil); err != nil || got != "name" {
		t.Fatalf("text = %q, %v", got, err)
	}
	if got, err := p.Confirm("Proceed?"); err != nil || !got {
		t.Fatalf("confirm = %v, %v", got, err)
	}
	remaining, err := io.ReadAll(in)
	if err != nil || string(remaining) != "passphrase\n" {
		t.Fatalf("remaining input = %q, %v", remaining, err)
	}
}

func TestCancelledReadIsReused(t *testing.T) {
	in := &waitingReader{called: make(chan struct{}, 2), input: make(chan byte, 1)}
	p := New(in, &bytes.Buffer{}, true)
	sig := make(chan os.Signal, 1)
	result := make(chan error, 1)
	go func() {
		_, err := p.next(sig, 0)
		result <- err
	}()
	select {
	case <-in.called:
	case <-time.After(time.Second):
		t.Fatal("read did not start")
	}
	sig <- os.Interrupt
	if err := <-result; !errors.Is(err, ErrCancelled) {
		t.Fatalf("cancellation = %v", err)
	}
	in.input <- 'x'
	got, err := p.next(make(chan os.Signal), 0)
	if err != nil || got != 'x' {
		t.Fatalf("next = %q, %v", got, err)
	}
	select {
	case <-in.called:
		t.Fatal("started a second read")
	default:
	}
}

type waitingReader struct {
	called chan struct{}
	input  chan byte
}

func (r *waitingReader) Read(b []byte) (int, error) {
	r.called <- struct{}{}
	b[0] = <-r.input
	return 1, nil
}

func TestCancellationAndConfirm(t *testing.T) {
	for _, input := range []string{"", "\x03", "\x04", "\x1b"} {
		p := New(strings.NewReader(input), &bytes.Buffer{}, true)
		_, err := p.Text("Name", "", nil)
		if !errors.Is(err, ErrCancelled) {
			t.Errorf("%q: %v", input, err)
		}
	}
	for _, input := range []string{"", "maybe\n", "\n", "no\n", "nao\n", "NÃO\n"} {
		p := New(strings.NewReader(input), &bytes.Buffer{}, true)
		yes, err := p.Confirm("Proceed?")
		if err != nil || yes {
			t.Errorf("%q: %v, %v", input, yes, err)
		}
	}
	for _, input := range []string{"y\n", "YES\n", "s\n", "SIM\n"} {
		p := New(strings.NewReader(input), &bytes.Buffer{}, true)
		yes, err := p.Confirm("Proceed?")
		if err != nil || !yes {
			t.Errorf("%q: %v, %v", input, yes, err)
		}
	}
}

func TestRenderWidthAndNoColor(t *testing.T) {
	lines := render("title", []Option{{Label: "éééééééééééé"}, {Label: "中文"}}, 0, false)
	if strings.Contains(strings.Join(lines, ""), "\x1b") {
		t.Fatal("NO_COLOR rendering has attributes")
	}
	if got := lineRows(lines[1], 10); got != 2 {
		t.Fatalf("wrapped rows = %d", got)
	}
	if got := lineRows(lines[2], 10); got != 1 {
		t.Fatalf("wide rows = %d", got)
	}
	if got := lineRows("éééééééééé", 0); got != 1 {
		t.Fatalf("unknown width = %d", got)
	}
	var out bytes.Buffer
	rows := draw(&out, lines, 10, 0)
	if rows != 4 {
		t.Fatalf("rows = %d", rows)
	}
	draw(&out, []string{"done"}, 10, rows)
	if !strings.Contains(out.String(), "\x1b[4A") {
		t.Fatal("redraw did not count wrapped rows")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func TestReadErrorIsNotCancellation(t *testing.T) {
	p := New(failingReader{}, &bytes.Buffer{}, true)
	_, err := p.Select("Choose", []Option{{Label: "one"}}, 0, "invalid")
	if err == nil || errors.Is(err, ErrCancelled) {
		t.Fatalf("error = %v", err)
	}
}

func TestNoColorInKeyMode(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var out bytes.Buffer
	p := New(strings.NewReader("\r"), &out, false)
	_, err := p.selectKeys(make(chan os.Signal), "Choose", []Option{{Label: "one", Detail: "installed"}}, 0, 80)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "\x1b[36m") || strings.Contains(out.String(), "\x1b[2m") {
		t.Fatal("color attributes found")
	}
}

func TestSecretReadsOneLineOutsideTerminal(t *testing.T) {
	var out strings.Builder
	key, err := New(strings.NewReader("abc-123\r\nnext\n"), &out, true).Secret("API key")
	if err != nil || key != "abc-123" || strings.Contains(out.String(), "abc") {
		t.Fatalf("%q %v %q", key, err, out.String())
	}
}
