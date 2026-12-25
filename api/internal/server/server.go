// Package server puts the endpoints together into one HTTP server: the routes, and what
// happens to every request on the way in and out.
package server

import (
	"log/slog"
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/storage"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Deps is everything the endpoints need from outside. Tests pass stand-ins for Cognito
// and S3, and a real database.
type Deps struct {
	DB             *client.Client
	Tokens         auth.Verifier
	Files          storage.Files
	AllowedOrigins []string
	Log            *slog.Logger
}

// New returns the whole API as one handler.
func New(deps Deps) http.Handler {
	mux := http.NewServeMux()
	for _, route := range routes(deps) {
		mux.Handle(route.pattern, web.Handle(deps.Log, route.handler))
	}
	return wrap(deps, mux)
}

// wrap adds what every request goes through on its way to its route, outermost first:
// the log, the panic guard, CORS, and JSON for unknown paths.
func wrap(deps Deps, mux *http.ServeMux) http.Handler {
	return logRequests(deps.Log,
		guardPanics(deps.Log,
			cors(deps.AllowedOrigins,
				jsonErrors(deps.Log, mux))))
}
