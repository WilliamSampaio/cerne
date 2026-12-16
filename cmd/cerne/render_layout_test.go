package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestStyledText(t *testing.T) {
	t.Run("color enabled wraps text", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		f := withTerminal(t, true)
		got := styledText(f, "title", ansiBold)
		want := ansiBold + "title" + ansiReset
		if got != want {
			t.Errorf("styledText() = %q, want %q", got, want)
		}
	})

	t.Run("color disabled returns text unchanged", func(t *testing.T) {
		var buf bytes.Buffer
		got := styledText(&buf, "title", ansiBold)
		if got != "title" {
			t.Errorf("styledText() = %q, want %q", got, "title")
		}
	})
}

func TestHeadingAndMarksKeepMeaningWithoutColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	f := withTerminal(t, true)
	if got := heading(f, "Title", "context"); got != "◆ Title  context" {
		t.Error(got)
	}
	for _, icon := range []string{"✓", "!", "✗", "–", "›"} {
		if got := mark(f, icon); got != icon {
			t.Error(got)
		}
	}
	t.Setenv("NO_COLOR", "")
	if got := heading(f, "Title", ""); got != ansiCyan+"◆"+ansiReset+" "+ansiBold+"Title"+ansiReset {
		t.Errorf("%q", got)
	}
}

func TestColumnWidth(t *testing.T) {
	labels := []string{"Branch", "Não rastreados", "Commit"}
	if got := columnWidth(labels); got != utf8.RuneCountInString("Não rastreados") {
		t.Errorf("columnWidth() = %d, want %d", got, utf8.RuneCountInString("Não rastreados"))
	}
	if got := columnWidth(nil); got != 0 {
		t.Errorf("columnWidth(nil) = %d, want 0", got)
	}
}

func TestRenderVersion(t *testing.T) {
	t.Run("non-TTY prints only the version line", func(t *testing.T) {
		var buf bytes.Buffer
		renderVersion(&buf)
		want := "cerne " + version + "\n"
		if buf.String() != want {
			t.Errorf("renderVersion() = %q, want %q", buf.String(), want)
		}
	})

	t.Run("TTY uses the heading", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		f := withTerminal(t, true)
		renderVersion(f)

		content, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		output := string(content)
		if output != heading(f, "cerne "+version, "")+"\n" {
			t.Errorf("unexpected version output:\n%s", output)
		}
	})

	t.Run("TTY with NO_COLOR uses the heading without ANSI", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		f := withTerminal(t, true)
		renderVersion(f)

		content, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		output := string(content)
		if strings.ContainsRune(output, '\x1b') {
			t.Errorf("output contains ANSI sequence with NO_COLOR set:\n%s", output)
		}
		if output != "◆ cerne "+version+"\n" {
			t.Errorf("unexpected version output with NO_COLOR set:\n%s", output)
		}
	})
}

func TestAlignedField(t *testing.T) {
	var buf bytes.Buffer
	width := columnWidth([]string{"Branch", "Commit"})
	got := alignedField(&buf, "Branch", width, "main")
	want := "Branch" + strings.Repeat(" ", (width-utf8.RuneCountInString("Branch"))+columnGap) + "main"
	if got != want {
		t.Errorf("alignedField() = %q, want %q", got, want)
	}
}
