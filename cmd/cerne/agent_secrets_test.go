package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn/fake"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/openai"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/session"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/wsctx"
)

func TestAgentFlowDoesNotExposeSecrets(t *testing.T) {
	const oldAccess = "SECRET_ACCESS_OLD_35"
	const newAccess = "SECRET_ACCESS_NEW_35"
	const oldRefresh = "SECRET_REFRESH_OLD_35"
	const newRefresh = "SECRET_REFRESH_NEW_35"
	const authCode = "SECRET_AUTH_CODE_35"
	home := t.TempDir()
	store := openai.NewStore(home)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make(chan string, 1)
	verifier := make(chan string, 1)
	var refreshes, revocations int
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(openai.Discovery{Issuer: server.URL, AuthorizationEndpoint: server.URL + "/authorize", TokenEndpoint: server.URL + "/token", RevocationEndpoint: server.URL + "/revoke", JWKSURI: server.URL + "/jwks", Algorithms: []string{"RS256"}})
		case "/jwks":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kty": "RSA", "kid": "test-key", "n": base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes())}}})
		case "/token":
			switch r.FormValue("grant_type") {
			case "authorization_code":
				if r.FormValue("code") != authCode {
					t.Errorf("authorization code mismatch")
				}
				verifier <- r.FormValue("code_verifier")
				idToken := signedAgentTestJWT(t, key, map[string]any{"iss": server.URL, "aud": "fake-client", "sub": "fake-subject", "email": "person@example.test", "nonce": <-nonce, "exp": time.Now().Add(time.Hour).Unix()})
				_ = json.NewEncoder(w).Encode(openai.TokenResponse{AccessToken: oldAccess, RefreshToken: oldRefresh, IDToken: idToken, ClientID: "fake-client", ExpiresIn: 1, Scope: "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"})
			case "refresh_token":
				refreshes++
				if r.FormValue("refresh_token") != oldRefresh {
					t.Errorf("refresh token mismatch")
				}
				_ = json.NewEncoder(w).Encode(openai.TokenResponse{AccessToken: newAccess, RefreshToken: newRefresh, ExpiresIn: 3600})
			default:
				t.Errorf("unexpected grant type")
			}
		case "/revoke":
			revocations++
			if r.FormValue("token") != newRefresh {
				t.Errorf("revocation token mismatch")
			}
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
		}
	}))
	defer server.Close()
	oldLogin, oldTerminal, oldDiscover, oldConnection, oldContext := agentLogin, setupInputIsTerminal, agentDiscover, agentConnection, agentContext
	defer func() {
		agentLogin, setupInputIsTerminal, agentDiscover, agentConnection, agentContext = oldLogin, oldTerminal, oldDiscover, oldConnection, oldContext
	}()
	setupInputIsTerminal = func() bool { return true }
	agentLogin = func(ctx context.Context, home string, _ func(string) error) (openai.Credential, error) {
		// The browser fails after the callback: with the address shown (OnURL), login must keep waiting (scenario 2).
		return openai.Login(ctx, openai.LoginConfig{Home: home, AuthBase: server.URL, HTTP: server.Client(), OnURL: func(string) {}, Browser: func(address string) error {
			parsed, err := url.Parse(address)
			if err != nil {
				return err
			}
			query := parsed.Query()
			nonce <- query.Get("nonce")
			callback := query.Get("redirect_uri") + "?state=" + url.QueryEscape(query.Get("state")) + "&code=" + url.QueryEscape(authCode) + "&client_id=fake-client"
			response, err := server.Client().Get(callback)
			if err != nil {
				return err
			}
			response.Body.Close()
			return errors.New("no browser")
		}})
	}
	agentDiscover = func(ctx context.Context, _ string, _ *http.Client) (openai.Discovery, error) {
		return openai.Discover(ctx, server.URL, server.Client())
	}
	agentContext = func(_ context.Context, cwd, repo string) (wsctx.Result, error) {
		return wsctx.Result{Mode: "generic", CWD: cwd}, nil
	}
	command := "env"
	if runtime.GOOS == "windows" {
		command = "Get-ChildItem Env:"
	}
	var actualVerifier string
	model := fake.New(nil, []fake.Step{
		{Events: []conn.Event{{Type: conn.ToolCallDone, CallID: "shell-1", Name: "shell", Arguments: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)}, {Type: conn.Final, Status: conn.Completed}}},
		{Check: func(request conn.Request) error {
			output := request.Items[len(request.Items)-1].Output
			for _, secret := range []string{oldAccess, newAccess, oldRefresh, newRefresh, authCode, actualVerifier} {
				if strings.Contains(output, secret) {
					t.Errorf("secret in child environment")
				}
			}
			return nil
		}, Events: []conn.Event{{Type: conn.TextDelta, Text: "done"}, {Type: conn.Final, Status: conn.Completed}}},
	})
	var usedToken string
	agentConnection = func(token string) conn.Connection { usedToken = token; return model }
	var stdout, stderr bytes.Buffer
	if code := runAgent([]string{"login"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("login code=%d stderr=%s", code, stderr.String())
	}
	actualVerifier = <-verifier
	if actualVerifier == "" {
		t.Fatal("missing code verifier")
	}
	if code := runAgent([]string{"--prompt", "inspect environment", "--model", "fake-model", "--allow", "shell"}, &stdout, &stderr, localizer{}, home); code != 0 {
		t.Fatalf("prompt code=%d stderr=%s", code, stderr.String())
	}
	if usedToken != newAccess || refreshes != 1 {
		t.Fatalf("token not refreshed: refreshes=%d", refreshes)
	}
	if code := runAgent([]string{"logout"}, &stdout, &stderr, localizer{}, home); code != 0 || revocations != 1 {
		t.Fatalf("logout code=%d revocations=%d stderr=%s", code, revocations, stderr.String())
	}
	sessions, err := session.List(filepath.Join(store.Root, "sessions"))
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions=%#v err=%v", sessions, err)
	}
	log, err := os.ReadFile(filepath.Join(store.Root, "sessions", sessions[0].ID+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	combined := string(log) + stdout.String() + stderr.String()
	for _, secret := range []string{oldAccess, newAccess, oldRefresh, newRefresh, authCode, actualVerifier} {
		if strings.Contains(combined, secret) {
			t.Errorf("secret appeared in output or session")
		}
	}
}

func strconvQuote(value string) string { data, _ := json.Marshal(value); return string(data) }

func signedAgentTestJWT(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "test-key"})
	payload, _ := json.Marshal(claims)
	message := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	hash := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
	if err != nil {
		t.Fatal(err)
	}
	return message + "." + base64.RawURLEncoding.EncodeToString(signature)
}
