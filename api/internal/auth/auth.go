// Package auth works out who is calling. A token proves only that: what the caller may
// do is a separate question, which the database answers.
package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Caller is the signed-in student behind a request.
type Caller struct {
	ID    string // the Cognito sub, which is also students.id
	Email string // empty for access tokens, which don't carry one
}

// Verifier checks a token and says whose it is. A token that isn't valid is
// ErrInvalidToken. Any other error means it couldn't be checked.
type Verifier interface {
	Verify(ctx context.Context, token string) (Caller, error)
}

var ErrInvalidToken = errors.New("invalid token")

// Handler is an endpoint for signed-in students. It's given the caller, so it can't be
// registered as public by mistake.
type Handler func(w http.ResponseWriter, r *http.Request, caller Caller) error

// Gate lets signed-in students through to an endpoint.
type Gate struct {
	Tokens Verifier
	DB     client.Runner
}

// SignedIn refuses a request with no valid token (401). For the rest, it makes sure the
// caller has a students row before the endpoint runs, since every other table refers to it.
func (g Gate) SignedIn(next Handler) web.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if token = strings.TrimSpace(token); !strings.EqualFold(scheme, "Bearer") || token == "" {
			return web.Unauthorized(nil)
		}
		caller, err := g.Tokens.Verify(r.Context(), token)
		if errors.Is(err, ErrInvalidToken) {
			return web.Unauthorized(err)
		}
		if err != nil {
			return err
		}
		if err := g.requireStudent(r.Context(), caller); err != nil {
			return err
		}
		return next(w, r, caller)
	}
}

// requireStudent creates the caller's students row if it's missing. It never changes the
// email of an existing one.
func (g Gate) requireStudent(ctx context.Context, caller Caller) error {
	var exists int
	err := g.DB.Get(ctx, &exists, client.NewQuery("students/ensure/EXISTS_student_by_sub.sql", caller.ID))
	if !errors.Is(err, sql.ErrNoRows) {
		return err // nil when the row is there
	}
	insert := client.NewQuery("students/ensure/UPSERT_student_sub_only.sql", caller.ID)
	if caller.Email != "" {
		insert = client.NewQuery("students/ensure/UPSERT_student.sql", caller.ID, caller.Email)
	}
	_, err = g.DB.Exec(ctx, insert)
	return err
}
