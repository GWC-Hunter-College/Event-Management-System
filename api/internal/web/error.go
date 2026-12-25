// Package web writes JSON responses and errors, the same way for every endpoint.
package web

import (
	"fmt"
	"net/http"
)

// Error is a refusal the caller is told about. An endpoint returns one, and Handle
// writes it as JSON. Any other error is a fault: it's logged, and the caller gets a 500
// that doesn't say why.
type Error struct {
	Status  int
	Message string
	Fields  []FieldError // what was wrong with the request, field by field
	Reason  error        // logged, never sent
}

// FieldError says what's wrong with one field of a request.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return fmt.Sprintf("%d: %s", e.Status, e.Message) }
func (e *Error) Unwrap() error { return e.Reason }

func refuse(status int, format string, args []any) *Error {
	return &Error{Status: status, Message: fmt.Sprintf(format, args...)}
}

func BadRequest(format string, args ...any) error { return refuse(http.StatusBadRequest, format, args) }
func Forbidden(format string, args ...any) error  { return refuse(http.StatusForbidden, format, args) }
func NotFound(format string, args ...any) error   { return refuse(http.StatusNotFound, format, args) }
func Conflict(format string, args ...any) error   { return refuse(http.StatusConflict, format, args) }

// Unauthorized means the request has no valid token. The reason is only logged.
func Unauthorized(reason error) error {
	return &Error{Status: http.StatusUnauthorized, Message: "Missing or invalid token", Reason: reason}
}

// Invalid means the body is JSON but some of its fields are wrong.
func Invalid(fields ...FieldError) error {
	return &Error{Status: http.StatusBadRequest, Message: "Validation failed", Fields: fields}
}
