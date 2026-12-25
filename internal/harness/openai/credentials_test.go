package openai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreWritesPrivateCredentialAndKeepsInstallID(t *testing.T) {
	store := NewStore(t.TempDir())
	id, err := store.InstallID()
	if err != nil {
		t.Fatal(err)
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
