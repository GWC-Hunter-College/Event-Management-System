package events_test

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/events"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// What the seed's history already says about the events that these tests change.
const (
	gameNightRenamed = `{
		"action": "updated", "label": "Game Night", "actor": "44444444-4444-4444-4444-444444444444", "role": "eboard", "clubs": [2],
		"old": {"title": "Board Games"}, "new": {"title": "Game Night"}
	}`
	hackathonCreated = `{
		"action": "created", "label": "Fall Community Hackathon", "actor": "33333333-3333-3333-3333-333333333333", "role": "owner", "clubs": [3, 4, 6],
		"old": null,
		"new": {
			"title": "Fall Community Hackathon", "location": "Library Hall", "rsvpLink": "https://events.example.edu/hackathon",
			"startDate": "2026-10-27T13:00:00Z", "endDate": "2026-10-28T01:00:00Z", "timezone": "America/New_York",
			"status": "posted", "description": "A full-day hackathon co-hosted by the CS, Math and Robotics clubs.",
			"associates": [4, 6]
		}
	}`
	hackathonFlyer = `{
		"action": "updated", "label": "Fall Community Hackathon", "actor": "33333333-3333-3333-3333-333333333333", "role": "owner", "clubs": [3, 4, 6],
		"old": {"thumbnailId": "a0000000-0000-0000-0000-00000000000a"}, "new": {"thumbnailId": "a0000000-0000-0000-0000-000000000006"}
	}`
)

func patch(api *apitest.API, student string, event int, body string) apitest.Response {
	api.Helper()
	return api.Send(student, "PATCH", fmt.Sprintf("/auth/events/%d", event), body)
}

// A draft is picked up again, saved, and then posted: the New event form's whole trip.
func TestUpdateDraft(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	const saved = `{
		"id": 5, "authorId": "11111111-1111-1111-1111-111111111111", "title": "Board Game Night",
		"location": %s, "rsvpLink": null, "status": "%s",
		"startDate": "2026-11-04T23:00:00Z", "endDate": "2026-11-05T01:00:00Z", "timezone": "America/New_York",
		"createdAt": "2026-10-12T15:30:00Z", "updatedAt": "2026-10-15T15:30:00Z",
		"description": "Bring a game.", "imageCount": 0, "images": [], "owners": ` + gwcOwner + `
	}`
	// Only what's sent changes. "draft" is what it is already.
	patch(api, apitest.Anthony, apitest.GameNight, `{
		"event": {"title": "Board Game Night", "startDate": "2026-11-04T18:00:00-05:00"}, "description": "Bring a game.", "status": "draft"
	}`).Want(200, `{"message": "Successfully updated event 5", "event": `+fmt.Sprintf(saved, "null", "draft")+`}`)
	api.Get("", "/events/5").WantError(404, "No events found with eventId 5")

	patch(api, apitest.Kelly, apitest.GameNight, `{"event": {"location": "Room 201"}, "status": "posted"}`).
		Want(200, `{"message": "Successfully updated event 5", "event": `+fmt.Sprintf(saved, `"Room 201"`, "posted")+`}`)
	api.Get("", "/events/5").Want(200, `{"message": "Successfully fetched event 5", "event": `+fmt.Sprintf(saved, `"Room 201"`, "posted")+`}`)

	// One entry for each request, whatever it changed.
	api.WantHistory(audit.Event, apitest.GameNight, gameNightRenamed, `{
		"action": "updated", "label": "Board Game Night", "actor": "44444444-4444-4444-4444-444444444444", "role": "eboard", "clubs": [2],
		"old": {"title": "Game Night", "startDate": "2026-11-04T22:00:00Z", "description": null},
		"new": {"title": "Board Game Night", "startDate": "2026-11-04T23:00:00Z", "description": "Bring a game."}
	}`, `{
		"action": "posted", "label": "Board Game Night", "actor": "11111111-1111-1111-1111-111111111111", "role": "owner", "clubs": [2],
		"old": {"location": null, "status": "draft"}, "new": {"location": "Room 201", "status": "posted"}
	}`)
}

func TestUpdateStatus(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	const unknown = "must be draft, posted or cancelled"
	status := func(value string) string { return fmt.Sprintf(`{"status": %s}`, value) }

	// Draft: it can only be posted, and only with a location.
	patch(api, apitest.Kelly, apitest.Speakers, status(`"cancelled"`)).WantInvalid("status", "can't change from draft to cancelled")
	patch(api, apitest.Kelly, apitest.GameNight, status(`"posted"`)).WantInvalid("event.location", "is required, except for a draft")
	patch(api, apitest.Kelly, apitest.GameNight, `{"event": {"location": ""}, "status": "posted"}`).WantInvalid("event.location", "is required, except for a draft")
	for _, value := range []string{`"archived"`, `"Posted"`, `""`, `null`} {
		patch(api, apitest.Kelly, apitest.Speakers, status(value)).WantInvalid("status", unknown)
	}
	// Then posted, cancelled, and posted again. Nothing goes back to being a draft.
	for _, step := range []struct{ now, to, problem string }{
		{"draft", "draft", ""},
		{"draft", "posted", ""},
		{"posted", "posted", ""},
		{"posted", "draft", "can't change from posted to draft"},
		{"posted", "cancelled", ""},
		{"cancelled", "cancelled", ""},
		{"cancelled", "draft", "can't change from cancelled to draft"},
		{"cancelled", "posted", ""},
	} {
		response := patch(api, apitest.Kelly, apitest.Speakers, status(`"`+step.to+`"`))
		if step.problem != "" {
			response.WantInvalid("status", step.problem)
			continue
		}
		var got struct{ Event struct{ Status string } }
		if response.Read(&got); got.Event.Status != step.to {
			t.Errorf("%s event: status %q after %q", step.now, got.Event.Status, step.to)
		}
	}
	// Sending the status it already has isn't a change, and a refusal isn't either.
	entry := func(action, from, to string) string {
		return fmt.Sprintf(`{
			"action": "%s", "label": "Speaker Series: Women in Tech", "actor": "%s", "role": "owner", "clubs": [2],
			"old": {"status": "%s"}, "new": {"status": "%s"}
		}`, action, apitest.Kelly, from, to)
	}
	api.WantHistory(audit.Event, apitest.Speakers,
		entry("posted", "draft", "posted"), entry("cancelled", "posted", "cancelled"), entry("posted", "cancelled", "posted"))

	// A cancelled event stays public, so it keeps its location.
	patch(api, apitest.Maria, apitest.Festival, `{"event": {"location": null}}`).WantInvalid("event.location", "is required, except for a draft")
}

// Null and blank text empty the optional fields. What isn't sent stays.
func TestUpdateEmptiesFields(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	type text struct{ Title, Location, RSVPLink, Description *string }
	read := func(response apitest.Response) text {
		t.Helper()
		var got struct{ Event text }
		response.Read(&got)
		return got.Event
	}
	value := func(text string) *string { return &text }
	title, talk := value("Speaker Series: Women in Tech"), value("A panel of alumni working in tech.")
	link := value("https://events.example.edu/speakers")

	for _, step := range []struct {
		body string
		want text
	}{
		{`{"event": {"rsvpLink": "https://events.example.edu/speakers"}}`, text{title, value("Room 101"), link, talk}},
		{`{"event": {"location": null}}`, text{title, nil, link, talk}},
		{`{"event": {"rsvpLink": ""}, "description": "  "}`, text{title, nil, nil, nil}},
		{`{"event": {"location": "Room 102"}, "description": "Soon."}`, text{title, value("Room 102"), nil, value("Soon.")}},
		{`{"description": null}`, text{title, value("Room 102"), nil, nil}},
	} {
		if got := read(patch(api, apitest.Kelly, apitest.Speakers, step.body)); !reflect.DeepEqual(got, step.want) {
			t.Errorf("after %s: %s", step.body, api.Get(apitest.Kelly, "/auth/events/6").Body)
		}
	}
	patch(api, apitest.Kelly, apitest.Speakers, `{"event": {"title": null, "startDate": null}}`).WantInvalid(
		"event.startDate", "must be a timestamp with an offset, such as 2026-10-01T13:00:00Z", "event.title", "is required")
}

func TestUpdateAssociates(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	hosts := func(response apitest.Response) (owner int, associates []int) {
		t.Helper()
		var got struct {
			Event struct {
				Owners struct {
					Owner      struct{ ID int }
					Associates []struct{ ID int }
				}
			}
		}
		response.Read(&got)
		for _, club := range got.Event.Owners.Associates {
			associates = append(associates, club.ID)
		}
		return got.Event.Owners.Owner.ID, associates
	}

	// One that doesn't exist undoes the whole request.
	patch(api, apitest.David, apitest.Hackathon, `{"event": {"title": "Hackathon"}, "associates": [7, 999]}`).
		WantInvalid("associates", "there's no club with id 999")
	if owner, associates := hosts(api.Get("", "/events/3")); owner != 3 || !reflect.DeepEqual(associates, []int{4, 6}) {
		t.Errorf("a refused update left owner %d and co-hosts %v", owner, associates)
	}

	// Aaron owns a co-host. The list replaces the old one, and can't touch the owner.
	response := patch(api, apitest.Aaron, apitest.Hackathon, `{"associates": [7, 3, 6, 7]}`)
	if owner, associates := hosts(response); owner != 3 || !reflect.DeepEqual(associates, []int{6, 7}) {
		t.Errorf("owner %d and co-hosts %v, want 3 and [6 7]", owner, associates)
	}
	// That took his own club off the event, so he can't change it any more. Art's owner can.
	patch(api, apitest.Aaron, apitest.Hackathon, `{"associates": [4]}`).WantError(403, notManager)
	if _, associates := hosts(patch(api, apitest.Olivia, apitest.Hackathon, `{"associates": null}`)); associates != nil {
		t.Errorf("co-hosts %v, want none", associates)
	}

	// The clubs in the history are those before and after, so the Math Club can see that it
	// was taken off.
	api.WantHistory(audit.Event, apitest.Hackathon, hackathonCreated, hackathonFlyer, `{
		"action": "updated", "label": "Fall Community Hackathon", "actor": "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", "role": "owner", "clubs": [3, 4, 6, 7],
		"old": {"associates": [4, 6]}, "new": {"associates": [6, 7]}
	}`, `{
		"action": "updated", "label": "Fall Community Hackathon", "actor": "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee", "role": "owner", "clubs": [3, 6, 7],
		"old": {"associates": [6, 7]}, "new": {"associates": []}
	}`)
}

func TestUpdateRefusals(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	before := api.Get("", "/events/3").Body

	api.Send("", "PATCH", "/auth/events/3", `{"status": "cancelled"}`).WantError(401, "Missing or invalid token")
	// A member, an owner of another club, and an admin. It's 403 whatever they send.
	for _, student := range []string{apitest.Li, apitest.Kelly, apitest.Kyle} {
		patch(api, student, apitest.Hackathon, `{"status": "cancelled"}`).WantError(403, notManager)
		patch(api, student, apitest.Hackathon, `{"status": 5}`).WantError(403, notManager)
	}
	patch(api, apitest.David, 999, `{}`).WantError(404, "No events found with eventId 999")
	patch(api, apitest.Ryan, apitest.MusicNight, `{}`).WantError(404, "No events found with eventId 9") // it's deleted
	api.Send(apitest.David, "PATCH", "/auth/events/hackathon", `{}`).WantError(400, "eventId must be a positive integer")
	patch(api, apitest.David, apitest.Hackathon, ``).WantError(400, "The body must be a JSON object")

	// The same rules as creating one, on what the event would be.
	patch(api, apitest.David, apitest.Hackathon, `{"event": {"startDate": "2026-10-28T01:00:00Z"}}`).WantInvalid("event.endDate", "must be after startDate")
	patch(api, apitest.David, apitest.Hackathon, `{"event": {"endDate": "2026-10-27T13:00:00Z"}}`).WantInvalid("event.endDate", "must be after startDate")
	patch(api, apitest.David, apitest.Hackathon, `{
		"event": {"title": " ", "location": "", "rsvpLink": "javascript:alert(1)", "timezone": "Mars"}, "associates": [-1], "description": 5
	}`).WantInvalid(
		"description", "has the wrong type",
		"event.rsvpLink", "must be a link that starts with http:// or https://",
		"event.timezone", "must be an IANA time zone, such as America/New_York",
		"associates", "must be a list of club ids",
		"event.title", "is required",
		"event.location", "is required, except for a draft",
	)

	if after := api.Get("", "/events/3").Body; after != before {
		t.Errorf("a refused update changed the event\nbefore %s\n after %s", before, after)
	}
	// Saving with no changes is fine. It counts as an update, but there's nothing to record.
	patch(api, apitest.David, apitest.Hackathon, `{}`).Want(200, `{"message": "Successfully updated event 3", "event": `+
		api.With(hackathon, `{"updatedAt": "2026-10-15T15:30:00Z", "images": []}`)+`}`)
	api.WantHistory(audit.Event, apitest.Hackathon, hackathonCreated, hackathonFlyer)

	// An event that was saved with other rules can still be cancelled.
	api.Run("UPDATE events SET end_date = start_date, rsvp_link = 'example.org' WHERE id = ?", apitest.Hackathon)
	if response := patch(api, apitest.David, apitest.Hackathon, `{"status": "cancelled"}`); response.Status != 200 {
		t.Errorf("cancelling it = %d %s", response.Status, response.Body)
	}
}

// Someone can delete an event just after an update has checked that it's there.
func TestLockDeletedEvent(t *testing.T) {
	t.Parallel()
	api, ctx := apitest.New(t), context.Background()
	apitest.WantRefusal(t, "a deleted event", api.DB.WithTx(ctx, func(tx *client.Tx) error {
		_, err := events.Lock(ctx, tx, apitest.MusicNight)
		return err
	}), "404: No events found with eventId 9")
}

// Several managers save different fields at the same moment. Nobody's change is lost.
func TestUpdatesAtOnce(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	changes := map[string]string{
		"title": `"Hackathon"`, "location": `"Gym"`, "rsvpLink": `"https://example.org/"`, "timezone": `"UTC"`,
		"startDate": `"2026-10-27T14:00:00Z"`, "endDate": `"2026-10-28T02:00:00Z"`,
	}
	var wait sync.WaitGroup
	for name, value := range changes {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if response := patch(api, apitest.David, apitest.Hackathon, fmt.Sprintf(`{"event": {"%s": %s}}`, name, value)); response.Status != 200 {
				t.Errorf("%s: %d %s", name, response.Status, response.Body)
			}
		}()
	}
	wait.Wait()
	api.Get("", "/events/3").Want(200, `{"message": "Successfully fetched event 3", "event": `+api.With(hackathon, `{
		"title": "Hackathon", "location": "Gym", "rsvpLink": "https://example.org/", "timezone": "UTC",
		"startDate": "2026-10-27T14:00:00Z", "endDate": "2026-10-28T02:00:00Z", "updatedAt": "2026-10-15T15:30:00Z", "images": []
	}`)+`}`)
}
