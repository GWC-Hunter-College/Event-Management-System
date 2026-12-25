package events_test

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
)

const (
	hackathon = `{
		"id": 3, "authorId": "33333333-3333-3333-3333-333333333333",
		"thumbnailId": "a0000000-0000-0000-0000-000000000006",
		"thumbnailUrl": "https://images.test/events/3/thumbnails/a0000000-0000-0000-0000-000000000006.png",
		"altText": "Fall Community Hackathon poster",
		"title": "Fall Community Hackathon", "location": "Library Hall",
		"rsvpLink": "https://events.example.edu/hackathon", "status": "posted",
		"startDate": "2026-10-27T13:00:00Z", "endDate": "2026-10-28T01:00:00Z", "timezone": "America/New_York",
		"createdAt": "2026-10-05T15:30:00Z", "updatedAt": "2026-10-13T15:30:00Z",
		"description": "A full-day hackathon co-hosted by the CS, Math and Robotics clubs.",
		"imageCount": 0,
		"owners": {
			"owner": {
				"id": 3, "name": "Hunter CS Club",
				"thumbnailUrl": "https://images.test/clubs/3/thumbnails/a0000000-0000-0000-0000-000000000002.png"
			},
			"associates": [{"id": 4, "name": "Math Club"}, {"id": 6, "name": "Robotics Club"}]
		}
	}`
	// No flyer, and the clubs have no logos.
	festival = `{
		"id": 4, "authorId": "55555555-5555-5555-5555-555555555555",
		"title": "International Food Festival", "location": "Student Center",
		"rsvpLink": "https://events.example.edu/foodfest", "status": "cancelled",
		"startDate": "2026-10-24T20:00:00Z", "endDate": "2026-10-25T00:00:00Z", "timezone": "America/New_York",
		"createdAt": "2026-10-01T15:30:00Z", "updatedAt": "2026-10-14T15:30:00Z",
		"description": "Food and culture from around the world, hosted by the Cooking, Drama and Art clubs.",
		"imageCount": 0, %s
		"owners": {
			"owner": {"id": 1, "name": "Cooking Club"},
			"associates": [{"id": 5, "name": "Drama Club"}, {"id": 7, "name": "Art Club"}]
		}
	}`
)

// list is a list parameter and the events it should find.
type list struct {
	query string
	want  []int
}

func check(api *apitest.API, student, path string, lists []list) {
	api.Helper()
	for _, list := range lists {
		if got := api.Get(student, path+list.query).IDs("events"); !reflect.DeepEqual(got, list.want) {
			api.Errorf("GET %s%s = %v, want %v", path, list.query, got, list.want)
		}
	}
}

// checkBadLists checks what every event list refuses.
func checkBadLists(api *apitest.API, student, path string) {
	api.Helper()
	const date = ". Use YYYY-MM-DD, or a timestamp with an offset such as 2026-10-01T13:00:00Z."
	for query, message := range map[string]string{
		"when=soon":                     "Invalid when. Use upcoming or past.",
		"when=":                         "Invalid when. Use upcoming or past.",
		"startDate=10/01/2026":          "Invalid startDate" + date,
		"startDate=2026-02-30":          "Invalid startDate" + date,
		"startDate=2026-10-01T13:00:00": "Invalid startDate" + date, // which time zone?
		"startDate=0001-01-01":          "Invalid startDate" + date,
		"endDate=tomorrow":              "Invalid endDate" + date,
		"endDate=9999-12-31":            "Invalid endDate" + date,
		"limit=0":                       "Invalid limit. Must be between 1 and 100.",
		"limit=101":                     "Invalid limit. Must be between 1 and 100.",
		"limit=ten":                     "Invalid limit. Must be between 1 and 100.",
		"page=-1":                       "Invalid page number. Must be a non-negative integer.",
		"page=1.5":                      "Invalid page number. Must be a non-negative integer.",
		"page=%zz":                      "The query string is malformed",
	} {
		api.Get(student, path+"?"+query).WantError(400, message)
	}
}

func TestList(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	// Nobody is signed in for any of these. It's 11:30 in New York on 2026-10-15.
	api.Get("", "/events?when=upcoming&startDate=2026-10-27").Want(200,
		`{"message": "Successfully fetched 1 events", "events": [`+hackathon+`]}`)
	api.Get("", "/events?startDate=2027-01-01").Want(200, `{"message": "Successfully fetched 0 events", "events": []}`)

	check(api, "", "/events", []list{
		// Verified clubs' events, soonest first. No drafts (5, 6), and nothing deleted (8, 9).
		{"", []int{7, 1, 10, 11, 2, 3}},
		{"?verified=true", []int{7, 1, 10, 11, 2, 3}},
		{"?verified=all", []int{7, 1, 10, 11, 2, 4, 3}}, // with the unverified Cooking Club's

		{"?when=upcoming", []int{11, 2, 3}}, // the one going on now hasn't ended
		{"?when=upcoming&verified=all", []int{11, 2, 4, 3}},
		{"?when=past", []int{10, 1, 7}}, // latest first

		{"?limit=2", []int{7, 1}},
		{"?limit=2&page=1", []int{10, 11}},
		{"?limit=2&page=3", []int{}},
		{"?page=2147483647&limit=100", []int{}},

		// A date is a whole day in New York. The hackathon is from 09:00 to 21:00 there on
		// October 27, which ends on October 28 in UTC.
		{"?startDate=2026-10-27&endDate=2026-10-27", []int{3}},
		{"?startDate=2026-10-28", []int{}},
		{"?endDate=2026-10-19", []int{7, 1, 10, 11}},
		{"?endDate=2026-10-20", []int{7, 1, 10, 11, 2}},
		// A timestamp is taken as given, and the end isn't in the range.
		{"?startDate=2026-10-28T00:00:00Z", []int{3}},
		{"?startDate=2026-10-27T21:00:00-04:00", []int{}},
		{"?endDate=2026-10-20T22:00:00.000Z", []int{7, 1, 10, 11}},
		{"?endDate=2026-10-20T22:00:01Z", []int{7, 1, 10, 11, 2}},
	})

	// The clocks go back on 2026-11-01, so that day in New York has 25 hours. This event is
	// in its last one.
	api.Run("INSERT INTO events (id, title, status, start_date, end_date) VALUES (30, 'x', 'posted', '2026-11-02 04:30:00', '2026-11-02 04:45:00')")
	check(api, "", "/events", []list{
		{"?verified=all&startDate=2026-11-01&endDate=2026-11-01", []int{30}},
		{"?verified=all&startDate=2026-11-02", []int{}},
		{"?startDate=2026-11-01", []int{}}, // no verified club owns it
	})

	// A public list doesn't look at tokens, so an expired one can't break it.
	stale := http.Header{"Authorization": {"Bearer stale"}}
	if got := api.SendWith(stale, "GET", "/events", ""); got.Status != 200 {
		t.Errorf("GET /events with a stale token = %d", got.Status)
	}

	checkBadLists(api, "", "/events")
	for _, value := range []string{"TRUE", "false", ""} {
		api.Get("", "/events?verified="+value).WantError(400, "Invalid verified. Use true or all.")
	}
}

func TestListForClub(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	api.Get("", "/clubs/3/events?startDate=2026-10-27").Want(200,
		`{"message": "Successfully fetched 1 events", "events": [`+hackathon+`]}`)
	check(api, "", "/clubs/3/events", []list{ // Hunter CS owns two and co-hosts the workshop
		{"", []int{11, 2, 3}},
		{"?when=past", []int{}},
		{"?limit=1&page=1", []int{2}},
	})
	check(api, "", "/clubs/2/events", []list{{"", []int{1, 2}}}) // not GWC's drafts
	check(api, "", "/clubs/5/events", []list{{"", []int{4}}})    // not Drama's deleted event
	check(api, "", "/clubs/9/events", []list{{"", []int{}}})

	// An unverified club's own list isn't filtered.
	api.Get("", "/clubs/1/events").Want(200,
		`{"message": "Successfully fetched 1 events", "events": [`+fmt.Sprintf(festival, "")+`]}`)

	checkBadLists(api, "", "/clubs/3/events")
	api.Get("", "/clubs/999/events").WantError(404, "Club with id 999 not found")
	api.Get("", "/clubs/cs/events").WantError(400, "clubId must be a positive integer")
}

func TestGet(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	// The flyer is in the gallery too, but isn't counted or repeated there.
	api.Get("", "/events/1").Want(200, `{
		"message": "Successfully fetched event 1",
		"event": {
			"id": 1, "authorId": "11111111-1111-1111-1111-111111111111",
			"thumbnailId": "a0000000-0000-0000-0000-000000000003",
			"thumbnailUrl": "https://images.test/events/1/thumbnails/a0000000-0000-0000-0000-000000000003.jpg",
			"altText": "Poster for the fall kickoff meeting",
			"title": "Fall Kickoff Meeting", "location": "Room 101",
			"rsvpLink": "https://events.example.edu/kickoff", "status": "posted",
			"startDate": "2026-09-25T21:00:00Z", "endDate": "2026-09-25T23:00:00Z", "timezone": "America/New_York",
			"createdAt": "2026-09-15T15:30:00Z", "updatedAt": "2026-09-20T15:30:00Z",
			"description": "Meet the board and hear the plan for the semester.",
			"imageCount": 2,
			"images": [
				"https://images.test/events/1/images/a0000000-0000-0000-0000-000000000004.jpg",
				"https://images.test/events/1/images/a0000000-0000-0000-0000-000000000005.jpg"
			],
			"owners": {
				"owner": {
					"id": 2, "name": "Girls Who Code @ Hunter",
					"thumbnailUrl": "https://images.test/clubs/2/thumbnails/a0000000-0000-0000-0000-000000000001.png"
				},
				"associates": []
			}
		}
	}`)
	// A cancelled event, of an unverified club, opens by direct link.
	api.Get("", "/events/4").Want(200,
		`{"message": "Successfully fetched event 4", "event": `+fmt.Sprintf(festival, `"images": [],`)+`}`)

	// Nothing optional, and nobody left behind it. The first change here also moves the
	// event's updatedAt, to the test's now.
	api.Run("UPDATE events SET fk_author_id = NULL WHERE id = ?", apitest.DemoDay)
	api.Run("DELETE FROM event_images WHERE fk_event_id = ?", apitest.DemoDay)
	api.Run("DELETE FROM events_to_clubs WHERE fk_event_id = ?", apitest.DemoDay)
	api.Get("", "/events/10").Want(200, `{
		"message": "Successfully fetched event 10",
		"event": {
			"id": 10, "authorId": null, "title": "Robotics Demo Day", "location": "Gym", "rsvpLink": null, "status": "posted",
			"startDate": "2026-10-13T19:00:00Z", "endDate": "2026-10-13T22:00:00Z", "timezone": "America/New_York",
			"createdAt": "2026-10-06T15:30:00Z", "updatedAt": "2026-10-15T15:30:00Z",
			"description": null, "imageCount": 0, "images": [], "owners": {"owner": null, "associates": []}
		}
	}`)

	// A draft and a deleted event look like one that never existed, whoever asks.
	for _, id := range []int{apitest.GameNight, apitest.Auditions, 999} {
		for _, student := range []string{"", apitest.Kelly} {
			api.Get(student, fmt.Sprintf("/events/%d", id)).WantError(404, fmt.Sprintf("No events found with eventId %d", id))
		}
	}
	for _, id := range []string{"%25", "1_", "0"} {
		api.Get("", "/events/"+id).WantError(400, "eventId must be a positive integer")
	}
}
