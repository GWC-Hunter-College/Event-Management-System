package images_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
)

const (
	kickoffFlyer   = "a0000000-0000-0000-0000-000000000003" // also in the event's gallery
	hackathonFlyer = "a0000000-0000-0000-0000-000000000006"
	notEventsClub  = "Only the e-board and owners of the event's clubs can do this"
)

// signFlyer does the first step and the upload.
func signFlyer(api *apitest.API, student string, event int) upload {
	api.Helper()
	link := sign(api, student, fmt.Sprintf("/auth/events/%d/thumbnails", event), "image/png", fmt.Sprintf("events/%d/thumbnails/", event), ".png")
	api.Files.Put(link.ObjectKey)
	return link
}

// confirmFlyer does the second step, through one of the event's clubs.
func confirmFlyer(api *apitest.API, student string, club, event int, body string) apitest.Response {
	api.Helper()
	return api.Send(student, "POST", fmt.Sprintf("/clubs/%d/events/%d/thumbnails/confirm", club, event), body)
}

func flyerSaved(event int, link upload) string {
	return fmt.Sprintf(`{"message": "Flyer saved", "eventId": %d, "thumbnailUrl": "https://images.test/%s"}`, event, link.ObjectKey)
}

// flyer is what an event object says about its flyer.
type flyer struct{ ThumbnailID, ThumbnailURL, AltText string }

func wantFlyer(api *apitest.API, student, path string, want flyer) {
	api.Helper()
	var got struct{ Event flyer }
	api.Get(student, path).Read(&got)
	if got.Event != want {
		api.Errorf("%s shows %+v\nwant %+v", path, got.Event, want)
	}
}

func TestFlyer(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	// Aaron owns the Math Club, a co-host. The file belongs to the club that owns the event.
	first := signFlyer(api, apitest.Aaron, apitest.Hackathon)
	withAltText := func(link upload, text string) string {
		return api.With(link.body("image/png"), fmt.Sprintf(`{"altText": "%s"}`, text))
	}
	confirmFlyer(api, apitest.Aaron, apitest.Math, apitest.Hackathon, withAltText(first, " Laptops and pizza. ")).Want(200, flyerSaved(apitest.Hackathon, first))
	shown := flyer{first.ImageID, "https://images.test/" + first.ObjectKey, "Laptops and pizza."}
	wantFlyer(api, "", "/events/3", shown)
	altText := "Laptops and pizza."
	wantImage(api, first.ImageID, image{
		Club: apitest.HunterCS, Uploader: apitest.Aaron, Purpose: "event-thumbnail", Key: first.ObjectKey,
		Filename: "new.file", Mimetype: "image/png", AltText: &altText,
	})

	// Confirming it again changes nothing, not even the alt text.
	confirmFlyer(api, apitest.David, apitest.HunterCS, apitest.Hackathon, withAltText(first, "Pizza.")).Want(200, flyerSaved(apitest.Hackathon, first))
	wantFlyer(api, "", "/events/3", shown)

	// The next flyer has no alt text, and doesn't take over the old one's.
	second := signFlyer(api, apitest.David, apitest.Hackathon)
	confirmFlyer(api, apitest.David, apitest.HunterCS, apitest.Hackathon, second.body("image/png")).Want(200, flyerSaved(apitest.Hackathon, second))
	wantFlyer(api, "", "/events/3", flyer{second.ImageID, "https://images.test/" + second.ObjectKey, ""})
	confirmFlyer(api, apitest.David, apitest.HunterCS, apitest.Hackathon, first.body("image/png")).
		WantError(409, "This upload was saved before, and has been replaced since. Upload the file again.")
	if got := deleted(api, hackathonFlyer, first.ImageID, second.ImageID); !reflect.DeepEqual(got, []bool{true, true, false}) {
		t.Errorf("deleted, oldest first = %v", got)
	}

	var entries []string
	rows, err := api.SQL.Query(`SELECT CONCAT_WS(' ', action, fk_actor_id, actor_role, club_ids, old_values, new_values)
		FROM audit_log WHERE entity_type = 'event' AND entity_id = 3 AND id > 6 ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var entry string
		if err := rows.Scan(&entry); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	want := []string{
		fmt.Sprintf(`updated %s owner [3, 4, 6] {"thumbnailId": "%s"} {"thumbnailId": "%s"}`, apitest.Aaron, hackathonFlyer, first.ImageID),
		fmt.Sprintf(`updated %s owner [3, 4, 6] {"thumbnailId": "%s"} {"thumbnailId": "%s"}`, apitest.David, first.ImageID, second.ImageID),
	}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("history\n got %q\nwant %q", entries, want)
	}
}

// The New event form: the event is created as a draft, and then its flyer is uploaded.
func TestFlyerOfDraft(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	api.Send(apitest.Anthony, "POST", "/clubs/2/events", `{
		"event": {"title": "Hack Night", "startDate": "2026-11-01T22:00:00Z", "endDate": "2026-11-01T23:00:00Z"}
	}`).Want(200, `{"message": "Successfully inserted event into database", "eventId": 12}`)
	link := signFlyer(api, apitest.Anthony, 12)
	filename, longest := strings.Repeat("🎉", 255), strings.Repeat("🎉", 1000)
	confirmFlyer(api, apitest.Anthony, apitest.GWC, 12, api.With(link.body("image/png"), fmt.Sprintf(`{"filename": "%s", "altText": "%s"}`, filename, longest))).
		Want(200, flyerSaved(12, link))
	wantImage(api, link.ImageID, image{
		Club: apitest.GWC, Uploader: apitest.Anthony, Purpose: "event-thumbnail", Key: link.ObjectKey, Filename: filename, Mimetype: "image/png", AltText: &longest,
	})
	wantFlyer(api, apitest.Kelly, "/auth/events/12", flyer{link.ImageID, "https://images.test/" + link.ObjectKey, longest})
	api.Get("", "/events/12").WantError(404, "No events found with eventId 12") // it's still a draft
	api.WantHistory(audit.Event, 12, `{
		"action": "created", "label": "Hack Night", "actor": "44444444-4444-4444-4444-444444444444", "role": "eboard", "clubs": [2], "old": null,
		"new": {
			"title": "Hack Night", "startDate": "2026-11-01T22:00:00Z", "endDate": "2026-11-01T23:00:00Z",
			"timezone": "America/New_York", "status": "draft", "associates": []
		}
	}`, fmt.Sprintf(`{
		"action": "updated", "label": "Hack Night", "actor": "44444444-4444-4444-4444-444444444444", "role": "eboard", "clubs": [2],
		"old": {"thumbnailId": null}, "new": {"thumbnailId": "%s"}
	}`, link.ImageID))
}

// The kickoff's flyer is also one of its photos, so replacing it doesn't delete the file.
func TestFlyerInGallery(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	old := flyer{kickoffFlyer, "https://images.test/events/1/thumbnails/" + kickoffFlyer + ".jpg", "Poster for the fall kickoff meeting"}
	wantFlyer(api, "", "/events/1", old)
	link := signFlyer(api, apitest.Kelly, apitest.Kickoff)
	confirmFlyer(api, apitest.Kelly, apitest.GWC, apitest.Kickoff, link.body("image/png")).Want(200, flyerSaved(apitest.Kickoff, link))
	if got := deleted(api, kickoffFlyer, link.ImageID); !reflect.DeepEqual(got, []bool{false, false}) {
		t.Errorf("deleted, old and new = %v", got)
	}
}

func TestFlyerRefusals(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	link := signFlyer(api, apitest.David, apitest.Hackathon)
	good := link.body("image/png")

	for _, step := range []string{"/auth/events/%s/thumbnails", "/clubs/3/events/%s/thumbnails/confirm"} {
		send := func(student, event, body string) apitest.Response {
			return api.Send(student, "POST", fmt.Sprintf(step, event), body)
		}
		send("", "3", good).WantError(401, "Missing or invalid token")
		// A member, an owner of another club, and an admin. It's 403 whatever they send.
		for _, student := range []string{apitest.Li, apitest.Kelly, apitest.Kyle} {
			send(student, "3", good).WantError(403, notEventsClub)
			send(student, "3", `{}`).WantError(403, notEventsClub)
		}
		send(apitest.David, "999", good).WantError(404, "No events found with eventId 999")
		send(apitest.Ryan, "9", good).WantError(404, "No events found with eventId 9") // it's deleted
		send(apitest.David, "hackathon", good).WantError(400, "eventId must be a positive integer")
	}
	api.Send(apitest.David, "POST", "/clubs/cs/events/3/thumbnails/confirm", good).WantError(400, "clubId must be a positive integer")
	// The event isn't one of GWC's.
	confirmFlyer(api, apitest.David, apitest.GWC, apitest.Hackathon, good).WantError(404, "No events found with eventId 3")

	// A file for another event, one from the club's logos, and one that isn't there.
	const another = "must be the one that came with the upload link"
	resume := signFlyer(api, apitest.Kelly, apitest.Resume)
	confirmFlyer(api, apitest.David, apitest.HunterCS, apitest.Hackathon, resume.body("image/png")).WantInvalid("objectKey", another)
	logo := sign(api, apitest.David, "/clubs/3/thumbnails", "image/png", "clubs/3/thumbnails/", ".png")
	api.Files.Put(logo.ObjectKey)
	confirmFlyer(api, apitest.David, apitest.HunterCS, apitest.Hackathon, logo.body("image/png")).WantInvalid("objectKey", another)
	missing := sign(api, apitest.David, "/auth/events/3/thumbnails", "image/png", "events/3/thumbnails/", ".png")
	confirmFlyer(api, apitest.David, apitest.HunterCS, apitest.Hackathon, missing.body("image/png")).WantInvalid("objectKey", "has no file yet, so upload it first")

	wantFlyer(api, "", "/events/3", flyer{
		hackathonFlyer, "https://images.test/events/3/thumbnails/" + hackathonFlyer + ".png", "Fall Community Hackathon poster",
	})
}

// One manager edits an event while another changes its flyer. Both changes stay.
func TestFlyerDuringUpdate(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	link := signFlyer(api, apitest.David, apitest.Hackathon)
	got := apitest.AtOnce(2, func(i int) apitest.Response {
		if i == 0 {
			return confirmFlyer(api, apitest.David, apitest.HunterCS, apitest.Hackathon, link.body("image/png"))
		}
		return api.Send(apitest.Aaron, "PATCH", "/auth/events/3", `{"event": {"title": "Hackathon"}}`)
	})
	if !reflect.DeepEqual(got, map[int]int{200: 2}) {
		t.Errorf("statuses = %v, want twice 200", got)
	}
	var after struct {
		Event struct{ Title, ThumbnailID string }
	}
	api.Get("", "/events/3").Read(&after)
	if after.Event.Title != "Hackathon" || after.Event.ThumbnailID != link.ImageID {
		t.Errorf("after both: %+v", after.Event)
	}
}
