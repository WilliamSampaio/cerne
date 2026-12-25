package openai

import (
	"context"
	"encoding/json"
	"github.com/WilliamSampaio/cerne-cli/internal/harness/conn"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

func TestStoreWritesPrivateCredentialAndKeepsInstallID(t *testing.T) {
	store := NewStore(t.TempDir())
	id, err := store.InstallID()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^urn:uuid:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id) {
		t.Fatalf("invalid host ID format: %q", id)
	}
	if err := store.Save(Credential{ClientID: "client", Subject: "subject", AccessToken: "access", RefreshToken: "refresh"}); err != nil {
		t.Fatal(err)
	}
	id2, _ := store.InstallID()
	if id != id2 {
		t.Fatal("install id changed")
	}
	path := store.credentialPath("client")
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("credential permissions: %v %v", info, err)
	}
	data, _ := os.ReadFile(path)
	if string(data) == "" {
		t.Fatal("empty credential")
	}
}

func TestInstallIDRepairsPreviouslyGeneratedMalformedID(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.ensure(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Root, "install-id")
	if err := os.WriteFile(path, []byte("urn:uuid:9730ae0cff75759000ac0a93686ff8c9"), 0o600); err != nil {
		t.Fatal(err)
	}
	id, err := store.InstallID()
	if err != nil {
		t.Fatal(err)
	}
	if id == "urn:uuid:9730ae0cff75759000ac0a93686ff8c9" {
		t.Fatal("malformed ID was reused")
	}
	if !regexp.MustCompile(`^urn:uuid:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id) {
		t.Fatalf("replacement ID: %q", id)
	}
}

func TestRefreshRotatesTokenUnderStoreLock(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Save(Credential{ClientID: "client", Subject: "subject", RefreshToken: "old"}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(TokenResponse{AccessToken: "new", RefreshToken: "new-refresh", ExpiresIn: 3600})
	}))
	defer server.Close()
	got, err := store.Refresh(context.Background(), OAuthConfig{Discovery: Discovery{TokenEndpoint: server.URL}, ClientID: "client", HTTP: server.Client()}, "client")
	if err != nil || got.AccessToken != "new" {
		t.Fatal(got, err)
	}
	saved, _ := store.Load("client")
	if saved.RefreshToken != "new-refresh" {
		t.Fatal(saved.RefreshToken)
	}
	if _, err := os.Stat(filepath.Join(store.Root, "locks", "client.lock")); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshInvalidGrantClearsTokens(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Save(Credential{ClientID: "client", Subject: "subject", AccessToken: "expired-access", RefreshToken: "invalid-refresh", AccessExpiresAt: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"invalid_grant"}}`))
	}))
	defer server.Close()
	_, err := store.Refresh(context.Background(), OAuthConfig{Discovery: Discovery{TokenEndpoint: server.URL}, ClientID: "client", HTTP: server.Client()}, "client")
	if !conn.IsCategory(err, conn.LoginRequired) {
		t.Fatalf("err=%v", err)
	}
	saved, err := store.Load("client")
	if err != nil || saved.AccessToken != "" || saved.RefreshToken != "" || saved.ClientID != "client" {
		t.Fatalf("saved=%#v err=%v", saved, err)
	}
}

func TestRefreshWithoutNewRefreshTokenKeepsTheCurrentOne(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Save(Credential{ClientID: "client", Subject: "subject", RefreshToken: "old"}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(TokenResponse{AccessToken: "new", ExpiresIn: 3600})
	}))
	defer server.Close()
	if _, err := store.Refresh(context.Background(), OAuthConfig{Discovery: Discovery{TokenEndpoint: server.URL}, ClientID: "client", HTTP: server.Client()}, "client"); err != nil {
		t.Fatal(err)
	}
	if saved, _ := store.Load("client"); saved.RefreshToken != "old" || saved.AccessToken != "new" {
		t.Fatalf("saved refresh=%q access=%q", saved.RefreshToken, saved.AccessToken)
	}
}

func TestModelClassesReadTheOldDefaultAndBindEachClass(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := os.MkdirAll(store.Root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Root, "default-model"), []byte("old-default\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if classes := store.Classes(); classes["default"] != "old-default" || classes["small"] != "" {
		t.Fatalf("classes=%v", classes)
	}
	if err := store.SetClass("small", "tiny"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetClass("default", "new-default"); err != nil {
		t.Fatal(err)
	}
	if classes := store.Classes(); classes["default"] != "new-default" || classes["small"] != "tiny" || classes["large"] != "" {
		t.Fatalf("classes=%v", classes)
	}
	if err := store.SetClass("huge", "x"); err == nil {
		t.Fatal("unknown class accepted")
	}
}
