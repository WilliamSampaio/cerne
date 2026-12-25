package openai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDiscoverDecodesOpenIDEndpointNames(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                "https://auth.example",
			"authorization_endpoint":                "https://auth.example/authorize",
			"token_endpoint":                        "https://auth.example/token",
			"revocation_endpoint":                   "https://auth.example/revoke",
			"jwks_uri":                              "https://auth.example/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	}))
	defer server.Close()
	discovery, err := Discover(context.Background(), server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if discovery.AuthorizationEndpoint != "https://auth.example/authorize" || discovery.TokenEndpoint != "https://auth.example/token" || discovery.JWKSURI != "https://auth.example/jwks" {
		t.Fatalf("discovery = %#v", discovery)
	}
}
