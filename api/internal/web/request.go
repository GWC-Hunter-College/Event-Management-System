package web

import (
	"net/http"
	"net/url"
	"strconv"
)

// ID reads a positive whole number from the path, such as the {clubId} in /clubs/{clubId}.
func ID(r *http.Request, name string) (int, error) {
	// 32 bits is the size of the database's ids.
	id, err := strconv.ParseInt(r.PathValue(name), 10, 32)
	if err != nil || id < 1 {
		return 0, BadRequest("%s must be a positive integer", name)
	}
	return int(id), nil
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
