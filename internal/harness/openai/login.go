package openai

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type LoginConfig struct {
	Home, AuthBase string
	HTTP           *http.Client
	Browser        func(string) error
	AppName        string
	OnURL          func(string)
}

func Login(ctx context.Context, config LoginConfig) (Credential, error) {
	store := NewStore(config.Home)
	host, err := store.InstallID()
	if err != nil {
		return Credential{}, err
	}
	client := config.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	authBase := config.AuthBase
	if authBase == "" {
		authBase = defaultAuthBase
	}
	discovery, err := Discover(ctx, authBase, client)
	if err != nil {
		return Credential{}, err
	}
	existing, _ := store.List()
	clientID := "dynamic_agent_client"
	if len(existing) > 0 {
		clientID = existing[0].ClientID
	}
	listener, err := net.Listen("tcp", "127.0.0.1:1455")
	if err != nil {
		listener, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return Credential{}, err
	}
	defer listener.Close()
	redirect := "http://127.0.0.1:" + port(listener) + "/auth/callback"
	state, nonce, verifier, err := NewOAuthAttempt(OAuthConfig{})
	if err != nil {
		return Credential{}, err
	}
	oauth := OAuthConfig{Discovery: discovery, ClientID: clientID, HostID: host, AppName: chooseAppName(config.AppName), RedirectURI: redirect, Scopes: []string{"openid", "profile", "email", "offline_access", "resource.invoke", "chatgpt.tokens.use.direct"}, HTTP: client}
	values := make(chan url.Values, 1)
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/callback" {
			http.NotFound(w, r)
			return
		}
		select {
		case values <- r.URL.Query():
		default:
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<html><body>Login complete. Return to the terminal.</body></html>")
	})}
	go server.Serve(listener)
	defer server.Shutdown(context.Background())
	address := oauth.AuthorizeURL(state, nonce, verifier)
	if config.OnURL != nil {
		config.OnURL(address)
	}
	browser := config.Browser
	if browser == nil {
		browser = OpenBrowser
	}
	// With the address already shown, a browser that does not open is not fatal: the person opens it by hand.
	if err := browser(address); err != nil && config.OnURL == nil {
		return Credential{}, fmt.Errorf("browser unavailable: %w", err)
	}
	timer := time.NewTimer(5 * time.Minute)
	defer timer.Stop()
	var callback url.Values
	select {
	case callback = <-values:
	case <-timer.C:
		return Credential{}, context.DeadlineExceeded
	case <-ctx.Done():
		return Credential{}, ctx.Err()
	}
	if callback.Get("state") != state {
		return Credential{}, fmt.Errorf("oauth state mismatch")
	}
	if callback.Get("error") != "" {
		return Credential{}, fmt.Errorf("oauth denied: %s", callback.Get("error"))
	}
	issued := callback.Get("client_id")
	if issued != "" {
		if clientID != "dynamic_agent_client" && issued != clientID {
			return Credential{}, fmt.Errorf("oauth client mismatch")
		}
		clientID = issued
	}
	if clientID == "dynamic_agent_client" {
		return Credential{}, fmt.Errorf("oauth registration incomplete")
	}
	oauth.ClientID = clientID
	token, err := oauth.Exchange(ctx, callback.Get("code"), verifier)
	if err != nil {
		return Credential{}, err
	}
	if !strings.Contains(" "+token.Scope+" ", " chatgpt.tokens.use.direct ") {
		return Credential{}, fmt.Errorf("chatgpt plan permission missing")
	}
	verifierJWT := Verifier{JWKSURL: discovery.JWKSURI, Issuer: discovery.Issuer, Audience: clientID, Algorithms: discovery.Algorithms, HTTP: client}
	claims, err := verifierJWT.Verify(ctx, token.IDToken, nonce)
	if err != nil {
		return Credential{}, err
	}
	credential := Credential{Email: claims.Email, Issuer: claims.Issuer, Subject: claims.Subject, ClientID: clientID, ExtAgentHostID: host, IDToken: token.IDToken, AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, TokenType: token.TokenType, Scopes: strings.Fields(token.Scope), AccessExpiresAt: time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)}
	if err := store.Save(credential); err != nil {
		return Credential{}, err
	}
	return credential, nil
}
func chooseAppName(name string) string {
	if name == "" {
		return "Cerne"
	}
	return name
}
func port(listener net.Listener) string {
	return strings.TrimPrefix(listener.Addr().String(), "127.0.0.1:")
}
func OpenBrowser(address string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.Command("open", address)
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	default:
		command = exec.Command("xdg-open", address)
	}
	return command.Start()
}
