package events_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/events"
)

const (
	notManager = "Only the e-board and owners of the event's clubs can do this"

	gwcOwner = `{
		"owner": {
			"id": 2, "name": "Girls Who Code @ Hunter",
			"thumbnailUrl": "https://images.test/clubs/2/thumbnails/a0000000-0000-0000-0000-000000000001.png"
		},
		"associates": []
	}`
	// A draft with as little in it as the seed has.
	gameNight = `{
		"id": 5, "authorId": "11111111-1111-1111-1111-111111111111", "title": "Game Night",
		"location": null, "rsvpLink": null, "status": "draft",
		"startDate": "2026-11-04T22:00:00Z", "endDate": "2026-11-05T01:00:00Z", "timezone": "America/New_York",
		"createdAt": "2026-10-12T15:30:00Z", "updatedAt": "2026-10-15T14:30:00Z",
		"description": null, "imageCount": 0, %s "owners": ` + gwcOwner + `
	}`
	speakers = `{
		"id": 6, "authorId": "22222222-2222-2222-2222-222222222222", "title": "Speaker Series: Women in Tech",
		"location": "Room 101", "rsvpLink": null, "status": "draft",
		"startDate": "2026-11-14T22:00:00Z", "endDate": "2026-11-14T23:30:00Z", "timezone": "America/New_York",
		"createdAt": "2026-10-10T15:30:00Z", "updatedAt": "2026-10-11T15:30:00Z",
		"description": "A panel of alumni working in tech.", "imageCount": 0, "owners": ` + gwcOwner + `
	}`
)

func TestRequireManager(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	// The hackathon's author has left Hunter CS's e-board.
	api.Run("UPDATE club_members SET role = 'member' WHERE fk_student_id = ? AND fk_club_id = ?", apitest.Shohruz, apitest.HunterCS)

	const refused = "403: " + notManager
	for _, test := range []struct {
		who, student string
		event        int
		want         string // "" when they're let through
	}{
		{"an owner of the club", apitest.David, apitest.Hackathon, ""},
		{"an owner of a co-host", apitest.Aaron, apitest.Hackathon, ""},
		{"an e-board member, on a draft", apitest.Anthony, apitest.Speakers, ""},
		{"an e-board member of an unverified club", apitest.James, apitest.Festival, ""},
		{"a member, who's also the author", apitest.Shohruz, apitest.Hackathon, refused},
		{"an owner of another club", apitest.Kelly, apitest.Hackathon, refused},
		{"an admin", apitest.Fatima, apitest.Speakers, refused},
		{"an unknown event", apitest.Kelly, 999, "404: No events found with eventId 999"},
		{"the owner, once it's deleted", apitest.Ryan, apitest.MusicNight, "404: No events found with eventId 9"},
	} {
		apitest.WantRefusal(t, test.who, events.RequireManager(context.Background(), api.DB, test.student, test.event), test.want)
	}
}

func TestDrafts(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	// The one updated last comes first.
	api.Get(apitest.Kelly, "/clubs/2/events/drafts").Want(200, `{
		"message": "Successfully fetched 2 events", "events": [`+fmt.Sprintf(gameNight, "")+`, `+speakers+`]
	}`)
	api.Get(apitest.David, "/clubs/3/events/drafts").Want(200, `{"message": "Successfully fetched 0 events", "events": []}`)
	check(api, apitest.Anthony, "/clubs/2/events/drafts", []list{
		{"?limit=1", []int{apitest.GameNight}},
		{"?limit=1&page=1", []int{apitest.Speakers}},
		{"?page=1", []int{}},
	})

	// A co-host helps to write a draft, so it's in that club's list too.
	api.Send(apitest.Kelly, "POST", "/clubs/2/events", `{"event": {"title": "Mixer", `+times+`}, "associates": [3]}`).Want(200, created(12))
	check(api, apitest.David, "/clubs/3/events/drafts", []list{{"", []int{12}}})
	check(api, apitest.Kelly, "/clubs/2/events/drafts", []list{{"", []int{12, apitest.GameNight, apitest.Speakers}}})

	api.Get("", "/clubs/2/events/drafts").WantError(401, "Missing or invalid token")
	for _, student := range []string{apitest.Li, apitest.David, apitest.Fatima} { // a member, another owner, an admin
		api.Get(student, "/clubs/2/events/drafts").WantError(403, forbidden)
	}
	api.Get(apitest.Kelly, "/clubs/999/events/drafts").WantError(404, "Club with id 999 not found")
	api.Get(apitest.Kelly, "/clubs/gwc/events/drafts").WantError(400, "clubId must be a positive integer")
	api.Get(apitest.Kelly, "/clubs/2/events/drafts?limit=0").WantError(400, "Invalid limit. Must be between 1 and 100.")
	api.Get(apitest.Kelly, "/clubs/2/events/drafts?page=-1").WantError(400, "Invalid page number. Must be a non-negative integer.")
}

func TestGetForManager(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	api.Get(apitest.Anthony, "/auth/events/5").Want(200, `{
		"message": "Successfully fetched event 5", "event": `+fmt.Sprintf(gameNight, `"images": [],`)+`
	}`)
	// Once an event is public, its managers see what everyone sees. Aaron's club is only a
	// co-host of the hackathon, and the festival is cancelled.
	for student, id := range map[string]int{apitest.Aaron: apitest.Hackathon, apitest.James: apitest.Festival, apitest.Kelly: apitest.Kickoff} {
		var public, manager any
		api.Get("", fmt.Sprintf("/events/%d", id)).Read(&public)
		api.Get(student, fmt.Sprintf("/auth/events/%d", id)).Read(&manager)
		if !reflect.DeepEqual(public, manager) {
			t.Errorf("event %d\n public: %v\nmanager: %v", id, public, manager)
		}
	}

	api.Get("", "/auth/events/5").WantError(401, "Missing or invalid token")
	for _, student := range []string{apitest.Li, apitest.David, apitest.Fatima} {
		api.Get(student, "/auth/events/5").WantError(403, notManager)
	}
	api.Get(apitest.Kelly, "/auth/events/999").WantError(404, "No events found with eventId 999")
	api.Get(apitest.Ryan, "/auth/events/9").WantError(404, "No events found with eventId 9") // it's deleted
	api.Get(apitest.Kelly, "/auth/events/game-night").WantError(400, "eventId must be a positive integer")
}
