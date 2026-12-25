package openai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAuthorizeURLUsesPKCEAndStableHost(t *testing.T) {
	config := OAuthConfig{Discovery: Discovery{AuthorizationEndpoint: "https://auth.example/authorize"}, ClientID: "dynamic_agent_client", HostID: "urn:uuid:host", AppName: "Cerne", RedirectURI: "http://127.0.0.1:1455/auth/callback", Scopes: []string{"openid", "chatgpt.tokens.use.direct"}}
	parsed, err := url.Parse(config.AuthorizeURL("state", "nonce", "verifier"))
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	for key, want := range map[string]string{"client_id": "dynamic_agent_client", "agent_name_hint": "Cerne", "ext_agent_host_id": "urn:uuid:host", "state": "state", "nonce": "nonce", "code_challenge_method": "S256", "redirect_uri": "http://127.0.0.1:1455/auth/callback"} {
		if query.Get(key) != want {
			t.Fatalf("%s=%q", key, query.Get(key))
		}
	}
	if query.Get("code_challenge") == "" {
		t.Fatal("missing challenge")
	}
}

func TestExchangePostsCodeVerifierAndRedirect(t *testing.T) {
	var form url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		form = r.PostForm
		json.NewEncoder(w).Encode(TokenResponse{AccessToken: "a", RefreshToken: "r", IDToken: "i", ExpiresIn: 3600, Scope: "openid chatgpt.tokens.use.direct"})
	}))
	defer server.Close()
	config := OAuthConfig{Discovery: Discovery{TokenEndpoint: server.URL}, ClientID: "client", RedirectURI: "http://127.0.0.1:1455/auth/callback", HTTP: server.Client()}
	token, err := config.Exchange(context.Background(), "code", "verifier")
	if err != nil || token.AccessToken != "a" {
		t.Fatal(token, err)
	}
	if form.Get("code_verifier") != "verifier" || form.Get("redirect_uri") != config.RedirectURI {
		t.Fatalf("%v", form)
	}
	if strings.Contains(server.URL, "access_token") {
		t.Fatal("token in url")
	}
}
