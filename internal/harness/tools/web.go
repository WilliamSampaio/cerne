package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// Web limits of contracts/web-fetch.md (spec 039).
const (
	webTimeout      = 30 * time.Second
	webMaxBody      = 2 << 20
	webMaxText      = 64 << 10
	webMaxRedirects = 5
)

// WebError is a web_fetch failure with one of the contract's codes.
type WebError struct{ Code, Detail string }

func (e *WebError) Error() string { return e.Code + ": " + e.Detail }

func webFail(code, format string, values ...any) error {
	return &WebError{Code: code, Detail: fmt.Sprintf(format, values...)}
}

// Fetcher reads web pages for web_fetch. Approve decides each host, the first one and every redirect target.
type Fetcher struct {
	Approve func(ctx context.Context, host string) error
	// dialAllowed lets a test reach its local server; there is no flag for it.
	dialAllowed func(netip.AddrPort) bool
}

var carrierNAT = netip.MustParsePrefix("100.64.0.0/10")
var thisNetwork = netip.MustParsePrefix("0.0.0.0/8")

// blockedAddress reports addresses web_fetch never connects to: loopback, private, link-local (metadata included),
// unspecified, multicast and carrier-grade NAT.
func blockedAddress(addr netip.Addr) bool {
	addr = addr.Unmap()
	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsUnspecified() || addr.IsMulticast() ||
		addr.IsLinkLocalMulticast() || addr.IsInterfaceLocalMulticast() || carrierNAT.Contains(addr) || thisNetwork.Contains(addr)
}

func checkURL(u *url.URL) error {
	if u.Scheme != "http" && u.Scheme != "https" {
		return webFail("web-url-invalid", "only http and https URLs are read")
	}
	if u.User != nil {
		return webFail("web-url-invalid", "URLs with credentials are refused")
	}
	if u.Hostname() == "" {
		return webFail("web-url-invalid", "the URL has no host")
	}
	return nil
}

func (f Fetcher) client() *http.Client {
	dialer := &net.Dialer{Timeout: webTimeout, Control: func(_, address string, _ syscall.RawConn) error {
		// Checked on the address actually connected, so a name that resolves to a blocked address is refused too.
		target, err := netip.ParseAddrPort(address)
		if err != nil {
			return webFail("web-address-blocked", "cannot check address %s", address)
		}
		if f.dialAllowed != nil && f.dialAllowed(target) {
			return nil
		}
		if blockedAddress(target.Addr()) {
			return webFail("web-address-blocked", "address %s is not on the public internet", target.Addr())
		}
		return nil
	}}
	transport := &http.Transport{Proxy: nil, DialContext: dialer.DialContext, TLSHandshakeTimeout: webTimeout, ForceAttemptHTTP2: true}
	return &http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > webMaxRedirects {
			return webFail("web-too-many-redirects", "more than %d redirects", webMaxRedirects)
		}
		if err := checkURL(req.URL); err != nil {
			return err
		}
		return f.approve(req.Context(), req.URL.Hostname())
	}}
}

func (f Fetcher) approve(ctx context.Context, host string) error {
	if f.Approve == nil {
		return webFail("web-host-not-approved", "reading %s was not approved", host)
	}
	return f.Approve(ctx, strings.ToLower(host))
}

// webPage is the result web_fetch gives the model.
type webPage struct {
	URL         string `json:"url_final"`
	Status      int    `json:"status"`
	Title       string `json:"title"`
	ContentType string `json:"content_type"`
	Text        string `json:"text"`
	Truncated   bool   `json:"truncated"`
}

// Fetch reads one page and returns it wrapped as untrusted content.
func (f Fetcher) Fetch(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", webFail("web-url-invalid", "%v", err)
	}
	if err := checkURL(u); err != nil {
		return "", err
	}
	if err := f.approve(ctx, u.Hostname()); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, webTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", webFail("web-url-invalid", "%v", err)
	}
	req.Header.Set("User-Agent", "cerne-agent")
	req.Header.Set("Accept", "text/html, text/plain, application/json;q=0.9, */*;q=0.1")
	resp, err := f.client().Do(req)
	if err != nil {
		return "", webError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", webFail("web-http-error", "status %d", resp.StatusCode)
	}
	contentType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if !acceptedType(contentType) {
		return "", webFail("web-unsupported-type", "content type %q is not text", contentType)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, webMaxBody+1))
	if err != nil {
		return "", webError(ctx, err)
	}
	if len(body) > webMaxBody {
		return "", webFail("web-too-large", "the page is larger than %d bytes", webMaxBody)
	}
	page := webPage{URL: resp.Request.URL.String(), Status: resp.StatusCode, ContentType: contentType, Text: string(body)}
	if contentType == "text/html" || contentType == "application/xhtml+xml" {
		page.Title, page.Text = htmlText(body, resp.Request.URL)
	}
	page.Text, page.Truncated = cutText(page.Text, webMaxText)
	data, err := json.Marshal(page) // escapes < and >, so the page cannot close the wrapper
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("<untrusted-web-content url=%q>\n%s\n</untrusted-web-content>", page.URL, data), nil
}

func webError(ctx context.Context, err error) error {
	var web *WebError
	if errors.As(err, &web) {
		return web
	}
	if errors.Is(err, context.DeadlineExceeded) || ctx.Err() == context.DeadlineExceeded {
		return webFail("web-timeout", "no complete answer in %s", webTimeout)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return webFail("web-http-error", "%v", err)
}

func acceptedType(contentType string) bool {
	return strings.HasPrefix(contentType, "text/") || contentType == "application/json" || contentType == "application/xml" || contentType == "application/xhtml+xml"
}

// cutText keeps at most limit bytes, on a character boundary.
func cutText(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut], true
}
