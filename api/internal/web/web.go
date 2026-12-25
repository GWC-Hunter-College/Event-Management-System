package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// Handler is an endpoint. It writes its own success response, and returns an error for
// Handle to write instead.
type Handler func(w http.ResponseWriter, r *http.Request) error

// Handle adapts a Handler to net/http.
func Handle(log *slog.Logger, handler Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := handler(w, r); err != nil {
			WriteError(w, r, log, err)
		}
	})
}

// JSON writes a success response.
func JSON(w http.ResponseWriter, body any) error {
	return write(w, http.StatusOK, body)
}

func write(w http.ResponseWriter, status int, body any) error {
	// Encoded in full first, so a failure can still become a 500.
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false) // keeps the & in signed URLs readable
	if err := encoder.Encode(body); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(encoded.Bytes()) // it fails only when the client has gone
	return nil
}

// WriteError writes the JSON for an error: {"error": "…"}, plus "errors" when fields of
// the request were wrong.
func WriteError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	var refusal *Error
	if !errors.As(err, &refusal) {
		if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
			return // the client hung up, so there's nobody to answer and nothing is wrong
		}
		log.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		refusal = &Error{Status: http.StatusInternalServerError, Message: "Internal server error"}
	} else if refusal.Reason != nil {
		log.InfoContext(r.Context(), "request refused", "method", r.Method, "path", r.URL.Path, "status", refusal.Status, "reason", refusal.Reason)
	}
	if refusal.Status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	_ = write(w, refusal.Status, struct {
		Error  string       `json:"error"`
		Errors []FieldError `json:"errors,omitempty"`
	}{refusal.Message, refusal.Fields})
}
