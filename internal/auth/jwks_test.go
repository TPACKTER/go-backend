package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
)

// fakeSupabase serves a JWKS with one ES256 key, like a Supabase project's
// /auth/v1/.well-known/jwks.json, and returns its URL and private key.
func fakeSupabase(t *testing.T) (string, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := key.PublicKey.ECDH()
	if err != nil {
		t.Fatal(err)
	}
	raw := pub.Bytes() // 0x04 || X || Y
	b64 := base64.RawURLEncoding.EncodeToString
	jwks := map[string]any{"keys": []map[string]string{{
		"kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig", "kid": "test-key",
		"x": b64(raw[1:33]), "y": b64(raw[33:]),
	}}}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, key
}

func TestJWKSVerifier(t *testing.T) {
	url, key := fakeSupabase(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	v, err := NewJWKSVerifier(ctx, url)
	if err != nil {
		t.Fatal(err)
	}

	claims := func(issuer string) jwt.RegisteredClaims {
		c := validClaims()
		c.Issuer = issuer
		return c
	}
	es256 := func(c jwt.RegisteredClaims) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodES256, c)
		tok.Header["kid"] = "test-key"
		s, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	otherKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	forged := jwt.NewWithClaims(jwt.SigningMethodES256, claims(url+"/auth/v1"))
	forged.Header["kid"] = "test-key"
	forgedToken, _ := forged.SignedString(otherKey)

	tests := []struct {
		name    string
		token   string
		wantErr bool
	}{
		{"valid", es256(claims(url + "/auth/v1")), false},
		{"wrong issuer", es256(claims("https://evil.example/auth/v1")), true},
		{"signed by another key", forgedToken, true},
		// A token signed with HS256 must not be accepted by the JWKS verifier,
		// whatever secret was used.
		{"hs256 not allowed", sign(t, jwt.SigningMethodHS256, []byte(secret), claims(url+"/auth/v1")), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, err := v.Verify(tc.token)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && id != userID {
				t.Fatalf("got user %s, want %s", id, userID)
			}
		})
	}
}
