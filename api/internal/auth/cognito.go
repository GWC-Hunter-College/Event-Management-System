package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Cognito verifies the tokens of one user pool and one app client.
type Cognito struct {
	clientID string
	keys     *keySet
	parser   *jwt.Parser
}

// NewCognito takes the pool's issuer URL, such as
// https://cognito-idp.us-east-1.amazonaws.com/us-east-1_abc123. It fetches the pool's
// public keys when the first token arrives, not now.
func NewCognito(issuer, clientID string) *Cognito {
	return &Cognito{
		clientID: clientID,
		keys:     &keySet{url: issuer + "/.well-known/jwks.json", client: &http.Client{Timeout: 5 * time.Second}},
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"RS256"}), // the only one Cognito uses
			jwt.WithIssuer(issuer),
			jwt.WithExpirationRequired(),
		),
	}
}

// IssuerURL returns a pool's issuer. A pool id starts with its region: us-east-1_abc123.
func IssuerURL(userPoolID string) (string, error) {
	region, name, ok := strings.Cut(userPoolID, "_")
	if !ok || region == "" || name == "" || strings.ContainsAny(userPoolID, "/:. ") {
		return "", fmt.Errorf("%q isn't a user pool id, such as us-east-1_abc123", userPoolID)
	}
	return "https://cognito-idp." + region + ".amazonaws.com/" + userPoolID, nil
}

type claims struct {
	jwt.RegisteredClaims
	Use      string `json:"token_use"`
	ClientID string `json:"client_id"`
	Email    string `json:"email"`
}

// Verify checks a token's signature, expiry, issuer and app client.
func (c *Cognito) Verify(ctx context.Context, token string) (Caller, error) {
	var got claims
	_, err := c.parser.ParseWithClaims(token, &got, func(token *jwt.Token) (any, error) {
		id, _ := token.Header["kid"].(string)
		return c.keys.get(ctx, id)
	})
	if errors.Is(err, errNoKeys) {
		return Caller{}, err // our problem, not the caller's
	}
	if err != nil {
		return Caller{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if got.Subject == "" {
		return Caller{}, fmt.Errorf("%w: it has no sub", ErrInvalidToken)
	}
	// Cognito puts the app client in client_id on access tokens, and in aud on ID tokens.
	switch {
	case got.Use == "access" && got.ClientID == c.clientID:
		return Caller{ID: got.Subject}, nil
	case got.Use == "id" && slices.Contains(got.Audience, c.clientID):
		return Caller{ID: got.Subject, Email: got.Email}, nil
	default:
		return Caller{}, fmt.Errorf("%w: it's a %q token for another app client", ErrInvalidToken, got.Use)
	}
}
