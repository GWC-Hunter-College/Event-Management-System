package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"slices"
	"time"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
)

// logRequests writes one line per request. It leaves out the query, the headers and the
// body, which can hold tokens and personal details.
func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		log.InfoContext(r.Context(), "request",
			"method", r.Method, "path", r.URL.Path, "status", recorder.status,
			"ms", time.Since(start).Milliseconds())
	})
}

// statusRecorder remembers the status a handler sent.
type statusRecorder struct {
	http.ResponseWriter
	status int
	sent   bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if !r.sent {
		r.status, r.sent = status, true
	}
	r.ResponseWriter.WriteHeader(status)
}

// guardPanics turns a panic into a 500 and logs where it happened, so that one broken
// request doesn't look like a dropped connection.
func guardPanics(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if value := recover(); value != nil {
				web.WriteError(w, r, log, fmt.Errorf("panic: %v\n%s", value, debug.Stack()))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// cors lets pages from the allowed origins call the API. "*" allows them all, which is
// safe here: callers prove who they are with a token the page has to hold, never with a
// cookie that a browser would send along by itself.
func cors(allowed []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		if slices.Contains(allowed, "*") {
			header.Set("Access-Control-Allow-Origin", "*")
		} else {
			header.Add("Vary", "Origin") // a cache mustn't give one site's answer to another
			if origin := r.Header.Get("Origin"); slices.Contains(allowed, origin) {
				header.Set("Access-Control-Allow-Origin", origin)
			}
		}
		// Before a request with a token or a JSON body, the browser asks if it may send it.
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			header.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			header.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			header.Set("Access-Control-Max-Age", "3600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// jsonErrors serves the routes. ServeMux answers a path it doesn't know (404), or a
// method the path doesn't take (405), in plain text, so this writes those as JSON.
func jsonErrors(log *slog.Logger, mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallback, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		plain := &headerOnly{header: http.Header{}}
		fallback.ServeHTTP(plain, r)
		switch plain.status {
		case http.StatusNotFound:
			web.WriteError(w, r, log, web.NotFound("There's nothing at %s", r.URL.Path))
		case http.StatusMethodNotAllowed:
			w.Header().Set("Allow", plain.header.Get("Allow"))
			web.WriteError(w, r, log, &web.Error{Status: plain.status, Message: r.URL.Path + " doesn't take " + r.Method})
		default: // a redirect, from a path like //clubs
			mux.ServeHTTP(w, r)
		}
	})
}

// headerOnly takes a response and keeps everything but its body.
type headerOnly struct {
	header http.Header
	status int
}

func (h *headerOnly) Header() http.Header         { return h.header }
func (h *headerOnly) Write(b []byte) (int, error) { return len(b), nil }
func (h *headerOnly) WriteHeader(status int)      { h.status = status }
