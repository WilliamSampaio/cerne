package openai

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const defaultAuthBase = "https://auth.openai.com"

type Discovery struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RevocationEndpoint    string   `json:"revocation_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	Algorithms            []string `json:"id_token_signing_alg_values_supported"`
}
type OAuthConfig struct {
	Discovery                              Discovery
	ClientID, HostID, AppName, RedirectURI string
	Scopes                                 []string
	HTTP                                   *http.Client
}

func Discover(ctx context.Context, base string, httpClient *http.Client) (Discovery, error) {
	client := httpClient
	if client == nil {
		client = http.DefaultClient
	}
	endpoint := strings.TrimRight(base, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Discovery{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return Discovery{}, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return Discovery{}, fmt.Errorf("openid discovery status %d", res.StatusCode)
	}
	var d Discovery
	if err := json.NewDecoder(res.Body).Decode(&d); err != nil {
		return d, err
	}
	return d, nil
}
func (c OAuthConfig) AuthorizeURL(state, nonce, verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	query := url.Values{"client_id": {c.ClientID}, "response_type": {"code"}, "redirect_uri": {c.RedirectURI}, "scope": {strings.Join(c.Scopes, " ")}, "resource": {"https://api.openai.com/v1"}, "state": {state}, "nonce": {nonce}, "code_challenge_method": {"S256"}, "code_challenge": {challenge}, "ext_agent_host_id": {c.HostID}}
	if c.ClientID == "dynamic_agent_client" {
		query.Set("agent_name_hint", c.AppName)
	}
	return c.Discovery.AuthorizationEndpoint + "?" + query.Encode()
}
func (c OAuthConfig) Exchange(ctx context.Context, code, verifier string) (TokenResponse, error) {
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {c.ClientID}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {c.RedirectURI}, "resource": {"https://api.openai.com/v1"}}
	return c.tokenRequest(ctx, form)
}
func (c OAuthConfig) Refresh(ctx context.Context, refresh string) (TokenResponse, error) {
	return c.tokenRequest(ctx, url.Values{"grant_type": {"refresh_token"}, "client_id": {c.ClientID}, "refresh_token": {refresh}, "resource": {"https://api.openai.com/v1"}})
}

func (c OAuthConfig) Revoke(ctx context.Context, refresh string) error {
	form := url.Values{"token": {refresh}, "token_type_hint": {"refresh_token"}, "client_id": {c.ClientID}}
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Discovery.RevocationEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		body, _ := io.ReadAll(res.Body)
		return classify(res.StatusCode, body)
	}
	return nil
}
func (c OAuthConfig) tokenRequest(ctx context.Context, form url.Values) (TokenResponse, error) {
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Discovery.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return TokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return TokenResponse{}, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		body, _ := io.ReadAll(res.Body)
		return TokenResponse{}, classify(res.StatusCode, body)
	}
	var token TokenResponse
	if err := json.NewDecoder(res.Body).Decode(&token); err != nil {
		return token, err
	}
	return token, nil
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	ClientID     string `json:"client_id"`
}

func randomString(size int) (string, error) {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}
func NewOAuthAttempt(c OAuthConfig) (state, nonce, verifier string, err error) {
	state, err = randomString(32)
	if err != nil {
		return
	}
	nonce, err = randomString(32)
	if err != nil {
		return
	}
	verifier, err = randomString(32)
	return
}
