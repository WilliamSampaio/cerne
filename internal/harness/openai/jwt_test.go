package openai

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestVerifyIDTokenRS256AndES256WhenAnnounced(t *testing.T) {
	now := time.Now().Unix()
	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	ecdsaKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	for _, tc := range []struct {
		name, alg, kid string
		sign           func([]byte) []byte
		jwk            map[string]any
	}{
		{"rsa", "RS256", "rsa", func(data []byte) []byte { return signRSA(t, rsaKey, data) }, map[string]any{"kty": "RSA", "kid": "rsa", "n": b64(rsaKey.PublicKey.N.Bytes()), "e": b64(big.NewInt(int64(rsaKey.PublicKey.E)).Bytes())}},
		{"ec", "ES256", "ec", func(data []byte) []byte { return signECDSA(t, ecdsaKey, data) }, map[string]any{"kty": "EC", "kid": "ec", "crv": "P-256", "x": b64(ecdsaKey.PublicKey.X.Bytes()), "y": b64(ecdsaKey.PublicKey.Y.Bytes())}},
	} {
		header := b64json(map[string]any{"alg": tc.alg, "kid": tc.kid, "typ": "JWT"})
		claims := b64json(map[string]any{"iss": "https://issuer", "aud": "client", "sub": "subject", "nonce": "nonce", "exp": now + 60})
		input := header + "." + claims
		token := input + "." + b64(tc.sign([]byte(input)))
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]any{"keys": []any{tc.jwk}})
		}))
		verifier := Verifier{JWKSURL: server.URL, Issuer: "https://issuer", Audience: "client", Algorithms: []string{tc.alg}, HTTP: server.Client()}
		if _, err := verifier.Verify(t.Context(), token, "nonce"); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		server.Close()
	}
}

func TestVerifyRejectsBadClaimsAndAlgorithms(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{"kty": "RSA", "kid": "k", "n": b64(key.PublicKey.N.Bytes()), "e": b64(big.NewInt(int64(key.PublicKey.E)).Bytes())}}})
	}))
	defer server.Close()
	makeToken := func(alg string, claims map[string]any) string {
		input := b64json(map[string]any{"alg": alg, "kid": "k"}) + "." + b64json(claims)
		return input + "." + b64(signRSA(t, key, []byte(input)))
	}
	base := map[string]any{"iss": "https://issuer", "aud": "client", "sub": "subject", "nonce": "nonce", "exp": time.Now().Unix() + 60}
	verifier := Verifier{JWKSURL: server.URL, Issuer: "https://issuer", Audience: "client", Algorithms: []string{"RS256"}, HTTP: server.Client()}
	for _, token := range []string{makeToken("none", base), makeToken("RS256", map[string]any{"iss": "bad", "aud": "client", "nonce": "nonce", "exp": time.Now().Unix() + 60}), makeToken("RS256", map[string]any{"iss": "https://issuer", "aud": "wrong", "nonce": "nonce", "exp": time.Now().Unix() + 60}), makeToken("RS256", map[string]any{"iss": "https://issuer", "aud": "client", "nonce": "other", "exp": time.Now().Unix() + 60}), makeToken("RS256", map[string]any{"iss": "https://issuer", "aud": "client", "nonce": "nonce", "exp": time.Now().Unix() - 61})} {
		if _, err := verifier.Verify(t.Context(), token, "nonce"); err == nil {
			t.Fatal("invalid token accepted")
		}
	}
}

func b64(data []byte) string {
	return strings.TrimRight(base64.RawURLEncoding.EncodeToString(data), "=")
}
func b64json(value any) string { data, _ := json.Marshal(value); return b64(data) }
func signRSA(t *testing.T, key *rsa.PrivateKey, data []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(data)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return sig
}
func signECDSA(t *testing.T, key *ecdsa.PrivateKey, data []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(data)
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	size := (key.Curve.Params().BitSize + 7) / 8
	out := make([]byte, size*2)
	r.FillBytes(out[:size])
	s.FillBytes(out[size:])
	return out
}

// Kept in the test to make generated signatures independent of helper packages.
var _ = x509.MarshalPKCS1PrivateKey
