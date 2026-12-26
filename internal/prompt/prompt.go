// Package prompt provides the three questions used by interactive setup.
package prompt

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

var ErrCancelled = errors.New("prompt cancelled")
var ErrNoOptions = errors.New("no enabled options")

type Option struct {
	Label    string
	Detail   string
	Disabled bool
}

type Prompt struct {
	In      io.Reader
	Out     io.Writer
	Plain   bool
	bytes   chan readResult
	pending bool
	readErr error
}

type readResult struct {
	b   byte
	n   int
	err error
}

func New(in io.Reader, out io.Writer, plain bool) *Prompt {
	return &Prompt{In: in, Out: out, Plain: plain}
}

// Keep at most one read in flight, including after cancellation or a timeout.
func (p *Prompt) start() {
	if p.pending || p.readErr != nil {
		return
	}
	if p.bytes == nil {
		p.bytes = make(chan readResult, 1)
	}
	p.pending = true
	go func() {
		var one [1]byte
		n, err := p.In.Read(one[:])
		p.bytes <- readResult{b: one[0], n: n, err: err}
	}()
}

func (p *Prompt) next(sig <-chan os.Signal, timeout time.Duration) (byte, error) {
	if p.readErr != nil {
		return decodeRead(readResult{err: p.readErr})
	}
	p.start()
	if timeout == 0 {
		select {
		case r := <-p.bytes:
			return p.received(r)
		case <-sig:
			return 0, ErrCancelled
		}
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-p.bytes:
		return p.received(r)
	case <-sig:
		return 0, ErrCancelled
	case <-timer.C:
		return 0, errTimeout
	}
}

func (p *Prompt) received(r readResult) (byte, error) {
	p.pending = false
	if r.n > 0 {
		p.readErr = r.err
		return r.b, nil
	}
	if r.err == nil {
		r.err = io.EOF
	}
	p.readErr = r.err
	return decodeRead(r)
}

var errTimeout = errors.New("key timeout")

func decodeRead(r readResult) (byte, error) {
	if errors.Is(r.err, io.EOF) {
		return 0, ErrCancelled
	}
	return r.b, r.err
}

func signals() (chan os.Signal, func()) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	return c, func() { signal.Stop(c) }
}

func (p *Prompt) line(sig <-chan os.Signal) (string, error) {
	var b strings.Builder
	for {
		c, err := p.next(sig, 0)
		if err != nil {
			return "", err
		}
		if c == 3 || c == 4 || c == 27 {
			return "", ErrCancelled
		}
		if c == '\n' {
			return strings.TrimSuffix(b.String(), "\r"), nil
		}
		b.WriteByte(c)
	}
}

func (p *Prompt) Select(title string, options []Option, suggested int, invalid string) (int, error) {
	if len(options) == 0 {
		return -1, ErrNoOptions
	}
	selected := suggested
	if selected < 0 || selected >= len(options) || options[selected].Disabled {
		selected = move(options, -1, 1)
	}
	if selected < 0 {
		return -1, ErrNoOptions
	}
	sig, stop := signals()
	defer stop()
	if !p.Plain && os.Getenv("TERM") != "dumb" && (os.Getenv("TERM") != "" || terminalWindows()) {
		if in, ok := p.In.(*os.File); ok {
			if out, ok := p.Out.(*os.File); ok {
				restore, width, err := keyMode(in, out)
				if err == nil {
					defer restore()
					return p.selectKeys(sig, title, options, selected, width)
				}
			}
		}
	}
	return p.selectNumber(sig, title, options, selected, invalid)
}

func (p *Prompt) color() bool {
	_, ok := p.Out.(*os.File)
	return ok && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
}

func move(options []Option, from, delta int) int {
	for i := 1; i <= len(options); i++ {
		j := (from + delta*i%len(options) + len(options)) % len(options)
		if !options[j].Disabled {
			return j
		}
	}
	return -1
}

func (p *Prompt) selectNumber(sig <-chan os.Signal, title string, options []Option, selected int, invalid string) (int, error) {
	fmt.Fprintln(p.Out, question(title, p.color()))
	for i, o := range options {
		mark := "○"
		if i == selected {
			mark = "●"
		}
		if o.Disabled {
			mark = "–"
		}
		fmt.Fprintf(p.Out, "  %d. %s %s", i+1, mark, o.Label)
		if o.Detail != "" {
			fmt.Fprint(p.Out, " — ", o.Detail)
		}
		fmt.Fprintln(p.Out)
	}
	for {
		fmt.Fprint(p.Out, "› ")
		s, err := p.line(sig)
		if err != nil {
			return -1, err
		}
		if strings.TrimSpace(s) == "" {
			return selected, nil
		}
		n, e := strconv.Atoi(strings.TrimSpace(s))
		if e == nil && n > 0 && n <= len(options) && !options[n-1].Disabled {
			return n - 1, nil
		}
		fmt.Fprintln(p.Out, invalid)
	}
}

func (p *Prompt) selectKeys(sig <-chan os.Signal, title string, options []Option, selected, width int) (int, error) {
	color := p.color()
	defer fmt.Fprint(p.Out, "\x1b[?25h")
	fmt.Fprint(p.Out, "\x1b[?25l")
	lines := render(title, options, selected, color)
	rows := draw(p.Out, lines, width, 0)
	for {
		c, err := p.next(sig, 0)
		if err != nil {
			return -1, err
		}
		switch c {
		case 3, 4:
			return -1, ErrCancelled
		case '\r', '\n':
			clear(p.Out, rows)
			fmt.Fprintln(p.Out, answered(title, options[selected].Label, color))
			return selected, nil
		case 'j':
			selected = move(options, selected, 1)
		case 'k':
			selected = move(options, selected, -1)
		case 27:
			c, err = p.next(sig, 35*time.Millisecond)
			if errors.Is(err, errTimeout) {
				return -1, ErrCancelled
			}
			if err != nil {
				return -1, err
			}
			if c != '[' && c != 'O' {
				return -1, ErrCancelled
			}
			c, err = p.next(sig, 35*time.Millisecond)
			if errors.Is(err, errTimeout) {
				return -1, ErrCancelled
			}
			if err != nil {
				return -1, err
			}
			switch c {
			case 'A':
				selected = move(options, selected, -1)
			case 'B':
				selected = move(options, selected, 1)
			case 'H':
				selected = move(options, -1, 1)
			case 'F':
				selected = move(options, 0, -1)
			case '1', '4':
				d, e := p.next(sig, 35*time.Millisecond)
				if e == nil && d == '~' {
					if c == '1' {
						selected = move(options, -1, 1)
					} else {
						selected = move(options, 0, -1)
					}
				}
			}
		default:
			if c >= '1' && c <= '9' {
				n := int(c - '1')
				if n < len(options) && !options[n].Disabled {
					selected = n
				}
			}
		}
		lines = render(title, options, selected, color)
		if out, ok := p.Out.(*os.File); ok {
			width = terminalWidth(out)
		}
		rows = draw(p.Out, lines, width, rows)
	}
}

func (p *Prompt) Text(title, suggested string, validate func(string) error) (string, error) {
	sig, stop := signals()
	defer stop()
	for {
		fmt.Fprint(p.Out, question(title, p.color()))
		if suggested != "" {
			fmt.Fprint(p.Out, " [", suggested, "]")
		}
		fmt.Fprint(p.Out, " › ")
		s, err := p.line(sig)
		if err != nil {
			return "", err
		}
		if s == "" {
			s = suggested
		}
		if validate != nil {
			if err := validate(s); err != nil {
				fmt.Fprintln(p.Out, err)
				continue
			}
		}
		return s, nil
	}
}

// Confirm defaults to refusal for empty, unknown, and closed input.
func (p *Prompt) Confirm(title string) (bool, error) {
	sig, stop := signals()
	defer stop()
	fmt.Fprint(p.Out, question(title, p.color()), " › ")
	s, err := p.line(sig)
	if errors.Is(err, ErrCancelled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "y", "yes", "s", "sim":
		return true, nil
	}
	return false, nil
}

func displayWidth(s string) int {
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if r >= 0x1100 && (r <= 0x115f || r >= 0x2e80 && r <= 0xa4cf || r >= 0xac00 && r <= 0xd7a3 || r >= 0xf900 && r <= 0xfaff || r >= 0xff01 && r <= 0xff60 || r >= 0xffe0 && r <= 0xffe6) {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// Secret reads one line without echo on a terminal (spec 040: API keys); elsewhere, one line of input.
func (p *Prompt) Secret(title string) (string, error) {
	sig, stop := signals()
	defer stop()
	fmt.Fprint(p.Out, question(title, p.color()), " › ")
	if in, ok := p.In.(*os.File); ok {
		out, ok := p.Out.(*os.File)
		if !ok {
			out = in // a terminal input is enough to turn echo off
		}
		restore, _, err := keyMode(in, out)
		if err != nil && out != in {
			restore, _, err = keyMode(in, in)
		}
		{
			if err == nil {
				defer func() { restore(); fmt.Fprintln(p.Out) }()
				var typed []byte
				for {
					c, err := p.next(sig, 0)
					if err != nil {
						return "", err
					}
					switch c {
					case 3, 4, 27:
						return "", ErrCancelled
					case '\r', '\n':
						return string(typed), nil
					case 8, 127:
						typed = typed[:max(len(typed)-1, 0)]
					default:
						typed = append(typed, c)
					}
				}
			}
		}
	}
	return p.line(sig)
}
