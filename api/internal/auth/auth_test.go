package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/golang-jwt/jwt/v5"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
	"github.com/GWC-Hunter-College/Event-Management-System/database/dbtest"
)

const (
	kelly    = "11111111-1111-1111-1111-111111111111" // in the seed, as kelly@example.com
	newcomer = "abcdef00-0000-4000-8000-000000000001" // not in the seed
)

// gated is a server with one endpoint behind the gate, which answers with its caller.
type gated struct {
	*testing.T
	url     string
	db      *sql.DB
	cognito *apitest.Cognito
}

func newGated(t *testing.T) *gated {
	t.Helper()
	config := dbtest.Seeded(t)
	db, err := client.Open(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	connector, err := mysql.NewConnector(&config)
	if err != nil {
		t.Fatal(err)
	}
	raw := sql.OpenDB(connector)
	t.Cleanup(func() { raw.Close() })

	cognito := apitest.NewCognito(t)
	gate := auth.Gate{Tokens: auth.NewCognito(cognito.Issuer, cognito.ClientID), DB: db}
	endpoint := gate.SignedIn(func(w http.ResponseWriter, _ *http.Request, caller auth.Caller) error {
		return web.JSON(w, caller)
	})
	server := httptest.NewServer(web.Handle(slog.New(slog.NewTextHandler(io.Discard, nil)), endpoint))
	t.Cleanup(server.Close)
	return &gated{T: t, url: server.URL, db: raw, cognito: cognito}
}

// call sends the Authorization header and returns the status and body.
func (g *gated) call(authorization string) (int, map[string]any, http.Header) {
	g.Helper()
	request, err := http.NewRequest(http.MethodGet, g.url, nil)
	if err != nil {
		g.Fatal(err)
	}
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		g.Fatal(err)
	}
	defer response.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		g.Fatal(err)
	}
	return response.StatusCode, body, response.Header
}

func (g *gated) admits(token, id, email string) {
	g.Helper()
	status, body, _ := g.call("Bearer " + token)
	if status != http.StatusOK || body["ID"] != id || body["Email"] != email {
		g.Errorf("got %d %v, want 200 for %s %q", status, body, id, email)
	}
}

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// email returns what students has for an id: ok is false when there's no row.
func (g *gated) email(id string) (email sql.NullString, ok bool) {
	g.Helper()
	err := g.db.QueryRow("SELECT email FROM students WHERE id = ?", id).Scan(&email)
	if err != nil && err != sql.ErrNoRows {
		g.Fatal(err)
	}
	return email, err == nil
}

func (g *gated) students() (count int) {
	g.Helper()
	if err := g.db.QueryRow("SELECT COUNT(*) FROM students").Scan(&count); err != nil {
		g.Fatal(err)
	}
	return count
}

func TestFirstRequestCreatesTheStudent(t *testing.T) {
	t.Parallel()
	t.Run("from an access token, with no email", func(t *testing.T) {
		t.Parallel()
		g := newGated(t)
		token := g.cognito.Sign(t, g.cognito.AccessClaims(newcomer), nil)
		g.admits(token, newcomer, "")
		if email, ok := g.email(newcomer); !ok || email.Valid {
			t.Errorf("email = %v, row = %v, want a row with a NULL email", email, ok)
		}
		g.admits(token, newcomer, "")
		if got := g.students(); got != 17 {
			t.Errorf("%d students after two requests, want the seed's 16 and one more", got)
		}
	})
	t.Run("from an ID token, with its email", func(t *testing.T) {
		t.Parallel()
		g := newGated(t)
		g.admits(g.cognito.Sign(t, g.cognito.IDClaims(newcomer, "new@example.com"), nil), newcomer, "new@example.com")
		if email, _ := g.email(newcomer); email.String != "new@example.com" {
			t.Errorf("email = %v", email)
		}
	})
	t.Run("never changing an email already there", func(t *testing.T) {
		t.Parallel()
		g := newGated(t)
		g.admits(g.cognito.Sign(t, g.cognito.IDClaims(kelly, "kelly@new.example.com"), nil), kelly, "kelly@new.example.com")
		if email, _ := g.email(kelly); email.String != "kelly@example.com" {
			t.Errorf("email = %v, want the seed's", email)
		}
	})
	t.Run("once, when a page sends several requests together", func(t *testing.T) {
		t.Parallel()
		g := newGated(t)
		token := g.cognito.Sign(t, g.cognito.AccessClaims(newcomer), nil)
		var pending sync.WaitGroup
		for range 8 {
			pending.Add(1)
			go func() {
				defer pending.Done()
				g.admits(token, newcomer, "")
			}()
		}
		pending.Wait()
		if got := g.students(); got != 17 {
			t.Errorf("%d students, want 17", got)
		}
	})
}

func TestTokensThatAreRefused(t *testing.T) {
	t.Parallel()
	g := newGated(t)
	access, id := g.cognito.AccessClaims(newcomer), g.cognito.IDClaims(newcomer, "new@example.com")
	sign := func(claims, changes jwt.MapClaims) string { return "Bearer " + g.cognito.Sign(t, claims, changes) }
	other := *g.cognito
	other.Key = newKey(t)
	unknown := *g.cognito
	unknown.KeyID = "made-up"

	// Two well-known forgeries: no signature, and one made with the public key as a password.
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, access).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	public := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&g.cognito.Key.PublicKey)})
	hmac := jwt.NewWithClaims(jwt.SigningMethodHS256, access)
	hmac.Header["kid"] = g.cognito.KeyID
	forged, err := hmac.SignedString(public)
	if err != nil {
		t.Fatal(err)
	}

	valid := sign(access, nil)
	for name, authorization := range map[string]string{
		"no header":                          "",
		"no token":                           "Bearer ",
		"another scheme":                     "Basic " + valid[len("Bearer "):],
		"not a token":                        "Bearer abc",
		"a changed signature":                valid[:len(valid)-8] + "AAAAAAAA",
		"expired":                            sign(access, jwt.MapClaims{"exp": time.Now().Add(-time.Minute).Unix()}),
		"no expiry":                          sign(access, jwt.MapClaims{"exp": nil}),
		"another user pool":                  sign(access, jwt.MapClaims{"iss": "https://example.com/pool"}),
		"an access token for another client": sign(access, jwt.MapClaims{"client_id": "other-client"}),
		"an ID token for another client":     sign(id, jwt.MapClaims{"aud": "other-client"}),
		"neither kind of token":              sign(access, jwt.MapClaims{"token_use": "refresh"}),
		"no sub":                             sign(access, jwt.MapClaims{"sub": nil}),
		"signed with another key":            "Bearer " + other.Sign(t, access, nil),
		"a key id the pool doesn't have":     "Bearer " + unknown.Sign(t, access, nil),
		"no signature":                       "Bearer " + unsigned,
		"signed with the public key":         "Bearer " + forged,
	} {
		status, body, header := g.call(authorization)
		if status != http.StatusUnauthorized || body["error"] != "Missing or invalid token" {
			t.Errorf("%s: got %d %v, want 401", name, status, body)
		}
		if header.Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("%s: WWW-Authenticate = %q", name, header.Get("WWW-Authenticate"))
		}
	}
	if got := g.students(); got != 16 {
		t.Errorf("%d students, want the seed's 16: a refused token creates nobody", got)
	}
	g.admits(valid[len("Bearer "):], newcomer, "") // so the refusals weren't about the claims they share
}

// When Cognito can't be reached, the caller did nothing wrong. A 401 would sign them out.
func TestUnreachableKeysAreAServerError(t *testing.T) {
	t.Parallel()
	g := newGated(t)
	g.cognito.Issuer = "http://127.0.0.1:1"
	gate := auth.Gate{Tokens: auth.NewCognito(g.cognito.Issuer, g.cognito.ClientID)}
	server := httptest.NewServer(web.Handle(slog.New(slog.NewTextHandler(io.Discard, nil)), gate.SignedIn(nil)))
	defer server.Close()
	g.url = server.URL
	for range 2 { // the second is within the minute that the fetch isn't tried again
		status, body, _ := g.call("Bearer " + g.cognito.Sign(t, g.cognito.AccessClaims(kelly), nil))
		if status != http.StatusInternalServerError || body["error"] != "Internal server error" {
			t.Errorf("got %d %v, want a 500 that doesn't say why", status, body)
		}
	}
}

func TestIssuerURL(t *testing.T) {
	if got, err := auth.IssuerURL("us-east-1_abc123"); err != nil || got != "https://cognito-idp.us-east-1.amazonaws.com/us-east-1_abc123" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, id := range []string{"", "abc123", "_abc", "us-east-1_", "https://example.com/us-east-1_abc"} {
		if got, err := auth.IssuerURL(id); err == nil {
			t.Errorf("IssuerURL(%q) = %q, want an error", id, got)
		}
	}
}
