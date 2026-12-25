package events

import (
	"net/http"
	"net/url"
	"strconv"
	"time"
	_ "time/tzdata" // the time zones, for machines that don't have them

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
)

// newYork is where Hunter College is. A date with no time means that whole day there.
var newYork = func() *time.Location {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err) // time/tzdata has it
	}
	return location
}()

// listArgs reads the parameters that every event list takes, and returns them in the
// order its query takes them: when, range start, range end, limit, offset. The rules are
// under "Proposed list parameters" in api/endpoints/events.md.
func listArgs(r *http.Request) ([]any, error) {
	query, err := web.Query(r)
	if err != nil {
		return nil, err
	}
	var when *string
	if query.Has("when") {
		value := query.Get("when")
		if value != "upcoming" && value != "past" {
			return nil, web.BadRequest("Invalid when. Use upcoming or past.")
		}
		when = &value
	}
	start, err := bound(query, "startDate", 0)
	if err != nil {
		return nil, err
	}
	// The range stops before its end, so a last day is in it when it ends a day later.
	end, err := bound(query, "endDate", 1)
	if err != nil {
		return nil, err
	}
	limit, offset, err := paging(query)
	if err != nil {
		return nil, err
	}
	return []any{when, start, end, limit, offset}, nil
}

// bound reads one end of the date range as a UTC time, or nil when it isn't set. A plain
// date is 00:00 in New York, that many days later. A full timestamp is taken as it is.
func bound(query url.Values, name string, daysLater int) (*time.Time, error) {
	if !query.Has(name) {
		return nil, nil
	}
	value := query.Get(name)
	bound, err := time.ParseInLocation(time.DateOnly, value, newYork)
	if err == nil {
		bound = bound.AddDate(0, 0, daysLater)
	} else {
		bound, err = time.Parse(time.RFC3339, value)
	}
	bound = bound.UTC()
	if err != nil || !storable(bound) {
		return nil, web.BadRequest("Invalid %s. Use YYYY-MM-DD, or a timestamp with an offset such as 2026-10-01T13:00:00Z.", name)
	}
	return &bound, nil
}

// storable says whether a MySQL DATETIME can hold a UTC time.
func storable(moment time.Time) bool { return moment.Year() >= 1000 && moment.Year() <= 9999 }

// paging reads limit and page, and returns the limit and the offset. Pages start at 0.
func paging(query url.Values) (limit, offset int, err error) {
	limit = 50
	if query.Has("limit") {
		if limit, err = strconv.Atoi(query.Get("limit")); err != nil || limit < 1 || limit > 100 {
			return 0, 0, web.BadRequest("Invalid limit. Must be between 1 and 100.")
		}
	}
	page := int64(0)
	if query.Has("page") {
		// 32 bits, so that page * limit always fits.
		if page, err = strconv.ParseInt(query.Get("page"), 10, 32); err != nil || page < 0 {
			return 0, 0, web.BadRequest("Invalid page number. Must be a non-negative integer.")
		}
	}
	return limit, int(page) * limit, nil
}
