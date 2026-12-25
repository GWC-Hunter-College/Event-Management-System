package web_test

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
)

func TestResponses(t *testing.T) {
	for name, test := range map[string]struct {
		endpoint web.Handler
		status   int
		body     string
		logged   string // what the log says about it, or empty for no line
	}{
		"success": {
			func(w http.ResponseWriter, _ *http.Request) error {
				return web.JSON(w, map[string]string{"url": "https://example.org/?a=1&b=2"})
			},
			200, `{"url":"https://example.org/?a=1&b=2"}`, "",
		},
		"not found": {
			func(http.ResponseWriter, *http.Request) error { return web.NotFound("Club with id %d not found", 7) },
			404, `{"error":"Club with id 7 not found"}`, "",
		},
		"bad fields": {
			func(http.ResponseWriter, *http.Request) error {
				return web.Invalid(web.FieldError{Field: "title", Message: "is required"})
			},
			400, `{"error":"Validation failed","errors":[{"field":"title","message":"is required"}]}`, "",
		},
		"not signed in": {
			func(http.ResponseWriter, *http.Request) error { return web.Unauthorized(errors.New("it expired")) },
			401, `{"error":"Missing or invalid token"}`, "it expired",
		},
		"a fault": {
			func(http.ResponseWriter, *http.Request) error { return errors.New("the database is down") },
			500, `{"error":"Internal server error"}`, "the database is down",
		},
		"a response that isn't JSON": {
			func(w http.ResponseWriter, _ *http.Request) error { return web.JSON(w, make(chan int)) },
			500, `{"error":"Internal server error"}`, "unsupported type",
		},
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			server := httptest.NewServer(web.Handle(slog.New(slog.NewTextHandler(&log, nil)), test.endpoint))
			response, err := http.Get(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			server.Close() // waits for the handler, so the log is complete
			if got := strings.TrimSpace(string(body)); response.StatusCode != test.status || got != test.body {
				t.Errorf("got %d %s, want %d %s", response.StatusCode, got, test.status, test.body)
			}
			if got := response.Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q", got)
			}
			if got := log.String(); (got == "") != (test.logged == "") || !strings.Contains(got, test.logged) {
				t.Errorf("log = %q, want it to say %q", got, test.logged)
			}
		})
	}
}
