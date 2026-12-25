package web

import (
	"net/http"
	"net/url"
	"strconv"
)

// ID reads a positive whole number from the path, such as the {clubId} in /clubs/{clubId}.
func ID(r *http.Request, name string) (int, error) {
	id, err := positive(r, name, 32) // the size of most of the database's ids
	return int(id), err
}

// BigID is ID for a table whose ids are 64 bits, because it gets many more rows.
func BigID(r *http.Request, name string) (int64, error) { return positive(r, name, 64) }

func positive(r *http.Request, name string, bits int) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, bits)
	if err != nil || id < 1 {
		return 0, BadRequest("%s must be a positive integer", name)
	}
	return id, nil
}

// Query reads the parameters after the ? in the URL. r.URL.Query() would drop the ones it
// can't read, and the endpoint would act as if they'd never been sent.
func Query(r *http.Request) (url.Values, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, BadRequest("The query string is malformed")
	}
	return query, nil
}
