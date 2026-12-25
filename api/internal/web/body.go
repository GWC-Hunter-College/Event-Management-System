package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// maxBody is far more than any request here needs. Images don't go through the API.
const maxBody = 1 << 20

// ReadJSON reads a request's JSON body into dest. It ignores fields that dest doesn't
// have.
func ReadJSON(w http.ResponseWriter, r *http.Request, dest any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	err := decoder.Decode(dest)
	if err == nil {
		if _, err := decoder.Token(); err != io.EOF {
			return BadRequest("The body must be one JSON object")
		}
		return nil
	}
	var tooBig *http.MaxBytesError
	var wrongType *json.UnmarshalTypeError
	switch {
	case errors.As(err, &tooBig):
		return &Error{Status: http.StatusRequestEntityTooLarge, Message: "The body is too large"}
	case errors.As(err, &wrongType) && wrongType.Field != "":
		return Invalid(FieldError{Field: wrongType.Field, Message: wrongTypeMessage})
	default:
		return BadRequest("The body must be a JSON object")
	}
}

const wrongTypeMessage = "has the wrong type"

// Field is a field of a request body. It knows whether it was sent, because an update
// changes only the fields that were. Null counts as sent, and as empty.
type Field[T any] struct {
	sent, wrongType bool
	value           T
}

// UnmarshalJSON is called for every field the body has. It never fails: Read reports a
// value of the wrong type, so that it's listed with everything else that's wrong.
func (f *Field[T]) UnmarshalJSON(data []byte) error {
	f.sent = true
	f.wrongType = json.Unmarshal(data, &f.value) != nil
	return nil
}

// Sent says whether the body has the field.
func (f Field[T]) Sent() bool { return f.sent }

// Read returns the field's value and whether it was sent. One of the wrong type is a
// problem, and counts as not sent.
func (f Field[T]) Read(name string, problems *Problems) (value T, sent bool) {
	if f.wrongType {
		problems.Check(false, name, wrongTypeMessage)
		return value, false
	}
	return f.value, f.sent
}

// How many characters the two kinds of text column hold.
const (
	MaxLine = 255       // a VARCHAR(255)
	MaxText = 65535 / 4 // a TEXT has 65,535 bytes, and a character takes up to 4
)

// ReadText is Read for text. It trims the space around it, and returns nil when that
// leaves nothing. The limit is in characters.
func ReadText(f Field[string], name string, limit int, problems *Problems) (text *string, sent bool) {
	value, sent := f.Read(name, problems)
	value = strings.TrimSpace(value)
	problems.Check(utf8.RuneCountInString(value) <= limit, name, fmt.Sprintf("must be at most %d characters", limit))
	if value == "" {
		return nil, sent
	}
	return &value, sent
}

// Problems collects what's wrong with a request, so that one answer can list all of it.
type Problems []FieldError

// Check notes a problem with a field, unless it's ok. Only a field's first problem is
// listed.
func (p *Problems) Check(ok bool, field, message string) {
	if !ok && !slices.ContainsFunc(*p, func(known FieldError) bool { return known.Field == field }) {
		*p = append(*p, FieldError{Field: field, Message: message})
	}
}

// CheckLink checks a link to another site, if there is one. The frontends put these in
// their pages, where one like javascript:... would run its code when someone clicks it.
func (p *Problems) CheckLink(link *string, field string) {
	if link == nil {
		return
	}
	parsed, err := url.Parse(*link)
	ok := err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
	p.Check(ok, field, "must be a link that starts with http:// or https://")
}

// Err is a 400 that lists the problems, or nil if there are none.
func (p Problems) Err() error {
	if len(p) == 0 {
		return nil
	}
	return Invalid(p...)
}
