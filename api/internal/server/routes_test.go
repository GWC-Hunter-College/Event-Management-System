package server

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
)

// public is every route that anyone may call without signing in.
var public = map[string]bool{
	"GET /health":                true,
	"GET /clubs":                 true,
	"GET /clubs/{clubId}":        true,
	"GET /clubs/{clubId}/events": true,
	"GET /events":                true,
	"GET /events/{eventId}":      true,
}

// noTokens is a user pool that never signed anything.
type noTokens struct{}

func (noTokens) Verify(context.Context, string) (auth.Caller, error) {
	return auth.Caller{}, auth.ErrInvalidToken
}

// TestEveryOtherRouteNeedsAToken catches a route that was registered without the gate.
func TestEveryOtherRouteNeedsAToken(t *testing.T) {
	// There's no database, so a request that got past the gate would be a 500.
	deps := Deps{Tokens: noTokens{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	server := httptest.NewServer(New(deps))
	defer server.Close()
	pathValue := regexp.MustCompile(`\{\w+\}`)
	for _, route := range routes(deps) {
		if public[route.pattern] {
			continue
		}
		method, path, _ := strings.Cut(route.pattern, " ")
		url := server.URL + pathValue.ReplaceAllString(path, "1")
		for _, header := range []map[string]string{nil, {"Authorization": "Bearer made-up"}} {
			response, body := send(t, method, url, header)
			want(t, response, body, 401, `{"error":"Missing or invalid token"}`)
		}
	}
}

// TestTheDocsListTheseRoutes checks the endpoint table in api/README.md: its New server
// column marks the routes this server has, and no others.
func TestTheDocsListTheseRoutes(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	built := map[string]bool{}
	for _, line := range strings.Split(string(readme), "\n") {
		// Access | Method | Path | What it does | Status | New server | …
		// Internal functions are in the table too, with a name in place of a path.
		cells := strings.Split(line, " | ")
		if len(cells) > 6 && strings.HasPrefix(cells[2], "`/") && strings.HasPrefix(cells[5], "[Built]") {
			built[cells[1]+" "+strings.Trim(cells[2], "`")] = true
		}
	}
	for _, route := range routes(Deps{}) {
		if !built[route.pattern] {
			t.Errorf("api/README.md doesn't mark %s as built", route.pattern)
		}
		delete(built, route.pattern)
	}
	for route := range built {
		t.Errorf("api/README.md marks %s as built, but the server doesn't have it", route)
	}
}
