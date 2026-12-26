package tools

import (
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestHTMLText(t *testing.T) {
	page, err := os.ReadFile("testdata/web/page.html")
	if err != nil {
		t.Fatal(err)
	}
	base, _ := url.Parse("https://example.com/a/b")
	title, text := htmlText(page, base)
	if title != "The Title" {
		t.Fatalf("title %q", title)
	}
	want := "Heading\nTom & Jerry <3 café\nSee the docs (https://example.com/docs?a=1) and nothing .\none\ntwo\nunclosed bold"
	if text != want {
		t.Fatalf("text:\n%s", text)
	}
	for _, hidden := range []string{"alert", "color", "comment", "enable scripts"} {
		if strings.Contains(text, hidden) {
			t.Fatalf("%q leaked: %s", hidden, text)
		}
	}
}

func TestCutTextKeepsCharacters(t *testing.T) {
	text, cut := cutText(strings.Repeat("é", 10), 5) // 2 bytes each: 5 bytes keep 2 characters
	if text != "éé" || !cut {
		t.Fatalf("%q %v", text, cut)
	}
	if text, cut := cutText("short", 64); text != "short" || cut {
		t.Fatalf("%q %v", text, cut)
	}
}
