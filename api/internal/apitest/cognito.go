// Package apitest is what the API's tests share. It's for tests only.
package apitest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Cognito stands in for a user pool: it signs tokens with a key made for the tests, and
// serves the public half where Cognito does. The API's own checks run against it
// unchanged, and nothing reaches AWS.
type Cognito struct {
	Issuer   string
	ClientID string
	KeyID    string
	Key      *rsa.PrivateKey
}

// Key returns a signing key. Making one is slow, so all of a package's tests share it.
var Key = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

func NewCognito(t testing.TB) *Cognito {
	t.Helper()
	c := &Cognito{ClientID: "test-client", KeyID: "test-key", Key: Key()}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(JWKS(c.KeyID, &c.Key.PublicKey))
	}))
	t.Cleanup(server.Close)
	c.Issuer = server.URL
	return c
}

// JWKS is the document a user pool publishes its keys in.
func JWKS(id string, key *rsa.PublicKey) []byte {
	encode := base64.RawURLEncoding.EncodeToString
	document, err := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kid": id, "kty": "RSA", "alg": "RS256", "use": "sig",
		"n": encode(key.N.Bytes()), "e": encode(big.NewInt(int64(key.E)).Bytes()),
	}}})
	if err != nil {
		panic(err)
	}
	return document
}

// AccessClaims are what Cognito puts in an access token, the kind the frontend sends.
func (c *Cognito) AccessClaims(sub string) jwt.MapClaims {
	return jwt.MapClaims{
		"iss": c.Issuer, "sub": sub, "token_use": "access", "client_id": c.ClientID,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	}
}

// IDClaims are what Cognito puts in an ID token. Only these have an email.
func (c *Cognito) IDClaims(sub, email string) jwt.MapClaims {
	return jwt.MapClaims{
		"iss": c.Issuer, "sub": sub, "token_use": "id", "aud": c.ClientID, "email": email,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	}
}

// Sign makes a token out of claims, with changes applied over them. A nil change removes
// the claim.
func (c *Cognito) Sign(t testing.TB, claims jwt.MapClaims, changes jwt.MapClaims) string {
	t.Helper()
	claims = maps.Clone(claims)
	for name, value := range changes {
		if claims[name] = value; value == nil {
			delete(claims, name)
		}
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = c.KeyID
	signed, err := token.SignedString(c.Key)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}
