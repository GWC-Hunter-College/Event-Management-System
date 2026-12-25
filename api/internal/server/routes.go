package server

import (
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
)

// route is one endpoint. Its pattern is a method and a path, as net/http's ServeMux
// takes them.
type route struct {
	pattern string
	handler web.Handler
}

// routes is every endpoint the API serves. The contracts are in api/endpoints/.
func routes(Deps) []route {
	return []route{
		{"GET /health", health},
	}
}

// health says that the server is up. It checks nothing else, so a slow database doesn't
// get a healthy server restarted.
func health(w http.ResponseWriter, _ *http.Request) error {
	return web.JSON(w, map[string]string{"greeting": "Server running"})
}
