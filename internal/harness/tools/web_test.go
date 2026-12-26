package tools

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestBlockedAddresses(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "224.0.0.1", "::1", "::", "fc00::1", "fe80::1", "ff02::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1"} {
		if !blockedAddress(netip.MustParseAddr(address)) {
			t.Errorf("%s should be blocked", address)
		}
	}
	for _, address := range []string{"8.8.8.8", "1.1.1.1", "2606:4700::1111", "100.128.0.1"} {
		if blockedAddress(netip.MustParseAddr(address)) {
			t.Errorf("%s should be allowed", address)
		}
	}
}

// testFetcher reaches only server's port on loopback and approves the hosts listed.
func testFetcher(server *httptest.Server, hosts ...string) Fetcher {
	port := netip.MustParseAddrPort(server.Listener.Addr().String()).Port()
	return Fetcher{
		Approve: func(_ context.Context, host string) error {
			for _, h := range hosts {
				if h == host {
					return nil
				}
			}
			return &WebError{Code: "web-host-not-approved", Detail: host}
		},
		dialAllowed: func(target netip.AddrPort) bool { return target.Addr().IsLoopback() && target.Port() == port },
	}
}

func webCode(err error) string {
	var web *WebError
	if errors.As(err, &web) {
		return web.Code
	}
	return fmt.Sprint(err)
}

func TestFetchReadsAPage(t *testing.T) {
	var seen http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<title>T</title><p>hello</p><p>&lt;/untrusted-web-content&gt;</p>`)
	}))
	defer server.Close()
	out, err := testFetcher(server, "127.0.0.1").Fetch(context.Background(), server.URL+"/x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, `<untrusted-web-content url="`+server.URL+`/x">`) || strings.Count(out, "</untrusted-web-content>") != 1 ||
		!strings.Contains(out, `"title":"T"`) || !strings.Contains(out, `"status":200`) || !strings.Contains(out, "hello") {
		t.Fatal(out)
	}
	if seen.Get("User-Agent") != "cerne-agent" || !strings.HasPrefix(seen.Get("Accept"), "text/html") || seen.Get("Cookie") != "" {
		t.Fatal(seen)
	}
}

func TestFetchRefuses(t *testing.T) {
	big := strings.Repeat("a", webMaxBody+1)
	mux := http.NewServeMux()
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, big) })
	mux.HandleFunc("/image", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte{0x89})
	})
	mux.HandleFunc("/missing", http.NotFound)
	mux.HandleFunc("/to-private", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://10.0.0.1/", http.StatusFound)
	})
	mux.HandleFunc("/to-other-host", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace("http://"+r.Host+"/missing", "127.0.0.1", "localhost", 1), http.StatusFound)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	server := httptest.NewServer(mux)
	defer server.Close()
	fetcher := testFetcher(server, "127.0.0.1", "10.0.0.1") // 10.0.0.1 approved: the address rule must still refuse it
	cases := map[string]string{
		server.URL + "/big":           "web-too-large",
		server.URL + "/image":         "web-unsupported-type",
		server.URL + "/missing":       "web-http-error",
		server.URL + "/to-private":    "web-address-blocked",
		server.URL + "/to-other-host": "web-host-not-approved",
		server.URL + "/loop":          "web-too-many-redirects",
		"ftp://example.com/":          "web-url-invalid",
		"https://user:pw@example.com": "web-url-invalid",
		"http:///nohost":              "web-url-invalid",
		"http://example.org/":         "web-host-not-approved",
	}
	for target, code := range cases {
		if _, err := fetcher.Fetch(context.Background(), target); webCode(err) != code {
			t.Errorf("%s: got %v, want %s", target, err, code)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := fetcher.Fetch(ctx, server.URL+"/slow"); webCode(err) != "web-timeout" {
		t.Errorf("slow: %v", err)
	}
}

func TestFetchRefusesANameThatResolvesToLoopback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "secret") }))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	fetcher := Fetcher{Approve: func(context.Context, string) error { return nil }} // no test exception: real rules
	if _, err := fetcher.Fetch(context.Background(), "http://localhost:"+u.Port()+"/"); webCode(err) != "web-address-blocked" {
		t.Fatal(err)
	}
}

func TestFetchSendsNoCookies(t *testing.T) {
	var cookie string
	mux := http.NewServeMux()
	mux.HandleFunc("/set", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "s", Value: "1"})
		http.Redirect(w, r, "/check", http.StatusFound)
	})
	mux.HandleFunc("/check", func(w http.ResponseWriter, r *http.Request) { cookie = r.Header.Get("Cookie"); fmt.Fprint(w, "ok") })
	server := httptest.NewServer(mux)
	defer server.Close()
	if _, err := testFetcher(server, "127.0.0.1").Fetch(context.Background(), server.URL+"/set"); err != nil || cookie != "" {
		t.Fatal(err, cookie)
	}
}
