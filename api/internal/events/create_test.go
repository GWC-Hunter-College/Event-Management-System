package events_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
)

const (
	forbidden = "Only the club's e-board and owners can do this"
	times     = `"startDate": "2026-10-30T22:00:00Z", "endDate": "2026-10-31T00:30:00Z"`
)

// created is the answer to creating an event. The seed's last event is 11.
func created(id int) string {
	return fmt.Sprintf(`{"message": "Successfully inserted event into database", "eventId": %d}`, id)
}

func TestCreatePosted(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	// What the New event form sends, with some fields the API has no use for.
	api.Send(apitest.Anthony, "POST", "/clubs/2/events", `{
		"event": {
			"title": " Hack Night ", "location": "Room 101", "rsvpLink": "https://events.example.edu/hack",
			"startDate": "2026-10-30T22:00:00.750Z", "endDate": "2026-10-30T20:30:00-04:00"
		},
		"description": "Bring a laptop.\n", "status": "posted", "associates": [4, 3, 4, 2],
		"flyer": "blob:https://example.org/1", "altText": "A laptop", "tags": ["code"]
	}`).Want(200, created(12))

	// Everyone can read it at once. Its own club isn't also a co-host.
	api.Get("", "/events/12").Want(200, `{
		"message": "Successfully fetched event 12",
		"event": {
			"id": 12, "authorId": "44444444-4444-4444-4444-444444444444",
			"title": "Hack Night", "location": "Room 101", "rsvpLink": "https://events.example.edu/hack", "status": "posted",
			"startDate": "2026-10-30T22:00:00Z", "endDate": "2026-10-31T00:30:00Z", "timezone": "America/New_York",
			"createdAt": "2026-10-15T15:30:00Z", "updatedAt": "2026-10-15T15:30:00Z",
			"description": "Bring a laptop.", "imageCount": 0, "images": [],
			"owners": {
				"owner": {
					"id": 2, "name": "Girls Who Code @ Hunter",
					"thumbnailUrl": "https://images.test/clubs/2/thumbnails/a0000000-0000-0000-0000-000000000001.png"
				},
				"associates": [
					{
						"id": 3, "name": "Hunter CS Club",
						"thumbnailUrl": "https://images.test/clubs/3/thumbnails/a0000000-0000-0000-0000-000000000002.png"
					},
					{"id": 4, "name": "Math Club"}
				]
			}
		}
	}`)
	api.WantHistory(audit.Event, 12, `{
		"action": "created", "label": "Hack Night", "actor": "44444444-4444-4444-4444-444444444444", "role": "eboard", "clubs": [2, 3, 4],
		"old": null,
		"new": {
			"title": "Hack Night", "location": "Room 101", "rsvpLink": "https://events.example.edu/hack", "status": "posted",
			"startDate": "2026-10-30T22:00:00Z", "endDate": "2026-10-31T00:30:00Z", "timezone": "America/New_York",
			"description": "Bring a laptop.", "associates": [3, 4]
		}
	}`)
}

func TestCreateDraft(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	// The least an event can have, for a club that isn't verified. Null is the same as
	// leaving an optional field out.
	api.Send(apitest.Maria, "POST", "/clubs/1/events", `{"event": {"title": "Potluck", `+times+`}}`).Want(200, created(12))
	api.Send(apitest.James, "POST", "/clubs/1/events", `{
		"event": {"title": "Bake Sale", "location": "", "rsvpLink": null, "timezone": "Asia/Kolkata", `+times+`},
		"description": " ", "status": "draft", "associates": null
	}`).Want(200, created(13))

	for _, path := range []string{"/events/12", "/events/13"} {
		if response := api.Get("", path); response.Status != 404 {
			t.Errorf("a draft is public: GET %s = %d %s", path, response.Status, response.Body)
		}
	}
	// Only its managers can read it.
	api.Get(apitest.James, "/auth/events/13").Want(200, `{
		"message": "Successfully fetched event 13",
		"event": {
			"id": 13, "authorId": "66666666-6666-6666-6666-666666666666", "title": "Bake Sale",
			"location": null, "rsvpLink": null, "status": "draft",
			"startDate": "2026-10-30T22:00:00Z", "endDate": "2026-10-31T00:30:00Z", "timezone": "Asia/Kolkata",
			"createdAt": "2026-10-15T15:30:00Z", "updatedAt": "2026-10-15T15:30:00Z",
			"description": null, "imageCount": 0, "images": [],
			"owners": {"owner": {"id": 1, "name": "Cooking Club"}, "associates": []}
		}
	}`)
	const history = `{
		"action": "created", "label": "%s", "actor": "%s", "role": "%s", "clubs": [1], "old": null,
		"new": {
			"title": "%[1]s", "status": "draft", "associates": [], "timezone": "%[4]s",
			"startDate": "2026-10-30T22:00:00Z", "endDate": "2026-10-31T00:30:00Z"
		}
	}`
	api.WantHistory(audit.Event, 12, fmt.Sprintf(history, "Potluck", apitest.Maria, "owner", "America/New_York"))
	api.WantHistory(audit.Event, 13, fmt.Sprintf(history, "Bake Sale", apitest.James, "eboard", "Asia/Kolkata"))
}

func TestCreateLongest(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	// As much text as each column holds: 255 characters, and 65,535 bytes.
	line := func(length int) string { return strings.Repeat("ñ", length) }
	link := func(length int) string { return "https://example.org/" + strings.Repeat("x", length-20) }
	event := func(title, location, rsvpLink, description string) string {
		return fmt.Sprintf(`{"event": {"title": "%s", "location": "%s", "rsvpLink": "%s", %s}, "description": "%s", "status": "posted"}`,
			title, location, rsvpLink, times, description)
	}
	api.Send(apitest.Kelly, "POST", "/clubs/2/events", event(line(255), line(255), link(255), strings.Repeat("😀", 16383))).Want(200, created(12))

	var got struct {
		Event struct{ Title, Location, RSVPLink, Description string }
	}
	api.Get("", "/events/12").Read(&got)
	if e := got.Event; e.Title != line(255) || e.Location != line(255) || e.RSVPLink != link(255) || e.Description != strings.Repeat("😀", 16383) {
		t.Errorf("the text changed: %+v", e)
	}
	api.Send(apitest.Kelly, "POST", "/clubs/2/events", event(line(256), line(256), link(256), strings.Repeat("😀", 16384))).Want(400, `{
		"error": "Validation failed",
		"errors": [
			{"field": "event.title", "message": "must be at most 255 characters"},
			{"field": "event.location", "message": "must be at most 255 characters"},
			{"field": "event.rsvpLink", "message": "must be at most 255 characters"},
			{"field": "description", "message": "must be at most 16383 characters"}
		]
	}`)
}

func TestCreateRefusals(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	const valid = `{"event": {"title": "Hack Night", ` + times + `}}`

	api.Send("", "POST", "/clubs/2/events", valid).WantError(401, "Missing or invalid token")
	// A member, an owner of another club, and an admin. It's 403 whatever they send.
	for _, student := range []string{apitest.Li, apitest.Shohruz, apitest.Fatima} {
		api.Send(student, "POST", "/clubs/2/events", valid).WantError(403, forbidden)
		api.Send(student, "POST", "/clubs/2/events", "{}").WantError(403, forbidden)
	}
	api.Send(apitest.Kelly, "POST", "/clubs/999/events", valid).WantError(404, "Club with id 999 not found")
	api.Send(apitest.Kelly, "POST", "/clubs/gwc/events", valid).WantError(400, "clubId must be a positive integer")
	api.Send(apitest.Kelly, "POST", "/clubs/2/events", "").WantError(400, "The body must be a JSON object")

	const (
		timestamp = "must be a timestamp with an offset, such as 2026-10-01T13:00:00Z"
		zone      = "must be an IANA time zone, such as America/New_York"
		status    = "must be draft or posted"
		clubIDs   = "must be a list of club ids"
	)
	for _, test := range []struct {
		body string
		want []string // each field and what's wrong with it, in turn
	}{
		{`{}`, []string{"event.title", "is required", "event.startDate", "is required", "event.endDate", "is required"}},
		{`{"event": {"title": " ", ` + times + `}}`, []string{"event.title", "is required"}},
		{`{"event": {"title": "Hack Night", ` + times + `}, "status": "posted"}`, []string{"event.location", "is required, except for a draft"}},

		// The old server's format, one with no offset, and years that MySQL doesn't have.
		{`{"event": {"title": "x", "startDate": "2026-10-30 22:00:00", "endDate": "2026-10-31T00:30:00"}}`,
			[]string{"event.startDate", timestamp, "event.endDate", timestamp}},
		{`{"event": {"title": "x", "startDate": "0999-12-31T23:59:59Z", "endDate": "9999-12-31T23:30:00-05:00"}}`,
			[]string{"event.startDate", timestamp, "event.endDate", timestamp}},
		{`{"event": {"title": "x", "startDate": null, "endDate": ""}}`, []string{"event.startDate", timestamp, "event.endDate", timestamp}},
		{`{"event": {"title": "x", "startDate": "2026-10-30T22:00:00Z", "endDate": "2026-10-30T18:00:00-04:00"}}`,
			[]string{"event.endDate", "must be after startDate"}},

		{`{"event": {"title": "x", ` + times + `, "timezone": "New York"}}`, []string{"event.timezone", zone}},
		{`{"event": {"title": "x", ` + times + `, "timezone": "Local"}}`, []string{"event.timezone", zone}},
		{`{"event": {"title": "x", ` + times + `, "timezone": ""}}`, []string{"event.timezone", zone}},
		{`{"event": {"title": "x", ` + times + `, "rsvpLink": "javascript:alert(1)"}}`,
			[]string{"event.rsvpLink", "must be a link that starts with http:// or https://"}},

		{`{"event": {"title": "x", ` + times + `, "location": "x"}, "status": "cancelled"}`, []string{"status", status}},
		{`{"event": {"title": "x", ` + times + `, "location": "x"}, "status": "POSTED"}`, []string{"status", status}},
		{`{"event": {"title": "x", ` + times + `, "location": "x"}, "status": null}`, []string{"status", status}},

		{`{"event": {"title": "x", ` + times + `}, "associates": [3, 0]}`, []string{"associates", clubIDs}},
		{`{"event": {"title": "x", ` + times + `}, "associates": [2147483648]}`, []string{"associates", clubIDs}},
		{`{"event": {"title": "x", ` + times + `}, "associates": 3}`, []string{"associates", "has the wrong type"}},
		// This one is refused by the database, once the event is already in it.
		{`{"event": {"title": "x", ` + times + `}, "associates": [3, 999]}`, []string{"associates", "there's no club with id 999"}},
	} {
		api.Send(apitest.Kelly, "POST", "/clubs/2/events", test.body).WantInvalid(test.want...)
	}

	// None of it left anything behind.
	var events, links, entries int
	if err := api.SQL.QueryRow(`SELECT (SELECT COUNT(*) FROM events WHERE id > 11), (SELECT COUNT(*) FROM events_to_clubs WHERE fk_event_id > 11),
		(SELECT COUNT(*) FROM audit_log WHERE action = 'created' AND entity_id > 11)`).Scan(&events, &links, &entries); err != nil {
		t.Fatal(err)
	}
	if events != 0 || links != 0 || entries != 0 {
		t.Errorf("refused requests left %d events, %d links to clubs and %d history entries", events, links, entries)
	}
}
