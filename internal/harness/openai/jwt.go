package openai

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"
)

type Verifier struct {
	JWKSURL, Issuer, Audience string
	Algorithms                []string
	HTTP                      *http.Client
}
type Claims struct {
	Subject, Email string
	Issuer         string
	Audience       any
	ExpiresAt      time.Time
	Nonce          string
}

func (v Verifier) Verify(ctx context.Context, token, nonce string) (Claims, error) {
	var zero Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return zero, errors.New("invalid id token")
	}
	var header struct{ Alg, Kid string }
	if err := decodeJWT(parts[0], &header); err != nil {
		return zero, err
	}
	algorithms := v.Algorithms
	if len(algorithms) == 0 {
		algorithms = []string{"RS256"}
	}
	if header.Alg == "none" || !contains(algorithms, header.Alg) {
		return zero, errors.New("id token algorithm rejected")
	}
	key, err := v.key(ctx, header.Kid)
	if err != nil {
		return zero, err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := verifySignature(header.Alg, key, sum[:], parts[2]); err != nil {
		return zero, err
	}
	var claims struct {
		Sub, Email, Iss, Nonce string
		Aud                    any
		Exp                    int64 `json:"exp"`
	}
	if err := decodeJWT(parts[1], &claims); err != nil {
		return zero, err
	}
	if claims.Iss != v.Issuer || !audienceMatches(claims.Aud, v.Audience) || claims.Nonce != nonce {
		return zero, errors.New("id token claims rejected")
	}
	if time.Now().Unix() > claims.Exp+60 {
		return zero, errors.New("id token expired")
	}
	return Claims{Subject: claims.Sub, Email: claims.Email, Issuer: claims.Iss, Audience: claims.Aud, ExpiresAt: time.Unix(claims.Exp, 0), Nonce: claims.Nonce}, nil
}

func (v Verifier) key(ctx context.Context, kid string) (any, error) {
	client := v.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.JWKSURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("jwks status %d", res.StatusCode)
	}
	var document struct {
		Keys []struct{ Kty, Kid, Alg, Crv, N, E, X, Y string } `json:"keys"`
	}
	if err := json.NewDecoder(res.Body).Decode(&document); err != nil {
		return nil, err
	}
	for _, key := range document.Keys {
		if key.Kid != kid {
			continue
		}
		switch key.Kty {
		case "RSA":
			n, err := decodeBig(key.N)
			if err != nil {
				return nil, err
			}
			e, err := decodeBig(key.E)
			if err != nil {
				return nil, err
			}
			return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
		case "EC":
			curve := map[string]elliptic.Curve{"P-256": elliptic.P256(), "P-384": elliptic.P384(), "P-521": elliptic.P521()}[key.Crv]
			if curve == nil {
				return nil, errors.New("unsupported ec curve")
			}
			x, err := decodeBig(key.X)
			if err != nil {
				return nil, err
			}
			y, err := decodeBig(key.Y)
			if err != nil {
				return nil, err
			}
			return &ecdsa.PublicKey{Curve: curve, X: x, Y: y}, nil
		}
	}
	return nil, errors.New("unknown jwk kid")
}
func decodeJWT(part string, value any) error {
	data, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}
func decodeBig(value string) (*big.Int, error) {
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	n := new(big.Int).SetBytes(data)
	if n.Sign() == 0 {
		return nil, errors.New("invalid jwk number")
	}
	return n, nil
}
func verifySignature(alg string, key any, digest []byte, encoded string) error {
	signature, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return err
	}
	switch alg {
	case "RS256":
		public, ok := key.(*rsa.PublicKey)
		if !ok {
			return errors.New("jwk type mismatch")
		}
		return rsa.VerifyPKCS1v15(public, crypto.SHA256, digest, signature)
	case "ES256":
		public, ok := key.(*ecdsa.PublicKey)
		if !ok || len(signature)%2 != 0 {
			return errors.New("jwk type mismatch")
		}
		half := len(signature) / 2
		return boolError(ecdsa.Verify(public, digest, new(big.Int).SetBytes(signature[:half]), new(big.Int).SetBytes(signature[half:])))
	}
	return errors.New("unsupported jwt algorithm")
}
func boolError(ok bool) error {
	if !ok {
		return errors.New("invalid id token signature")
	}
	return nil
}
func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
func audienceMatches(value any, want string) bool {
	switch v := value.(type) {
	case string:
		return v == want
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}
