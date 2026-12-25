package images_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
)

const (
	clubNotVerified = "Only verified clubs can upload images"
	hostNotVerified = "Only verified clubs can upload images, and this event's host club isn't verified"
)

func verify(api *apitest.API, club int) {
	api.Helper()
	api.Run("INSERT INTO verified_clubs (fk_club_id) VALUES (?)", club)
}

func unverify(api *apitest.API, club int) {
	api.Helper()
	api.Run("DELETE FROM verified_clubs WHERE fk_club_id = ?", club)
}

// A new club isn't verified, so its logo has to wait until it is.
func TestLogoOfNewClub(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	api.Send(apitest.Newcomer, "POST", "/clubs", `{"club": {"name": "Chess Club"}}`).Want(200, `{"message": "Successfully inserted club into database", "clubId": 10}`)
	for _, path := range []string{"/clubs/10/thumbnails", "/clubs/10/thumbnails/confirm"} {
		// It's 403 whatever its owner sends. Anyone else is only told that they can't manage it.
		api.Send(apitest.Newcomer, "POST", path, `{"filename": "new.file", "mimetype": "image/png", "size": 2048}`).WantError(403, clubNotVerified)
		api.Send(apitest.Newcomer, "POST", path, `{}`).WantError(403, clubNotVerified)
		api.Send(apitest.Kelly, "POST", path, `{}`).WantError(403, notManager)
	}

	verify(api, 10)
	chess, response := newLogo(api, apitest.Newcomer, 10, "image/webp", ".webp")
	response.Want(200, logoSaved(10, chess))
	api.WantHistory(audit.Club, 10, `{
		"action": "created", "label": "Chess Club", "actor": "00000000-0000-0000-0000-000000000000", "role": "owner", "clubs": [10],
		"old": null, "new": {"name": "Chess Club", "tags": []}
	}`, fmt.Sprintf(`{
		"action": "updated", "label": "Chess Club", "actor": "00000000-0000-0000-0000-000000000000", "role": "owner", "clubs": [10],
		"old": {"thumbnailId": null}, "new": {"thumbnailId": "%s"}
	}`, chess.ImageID))
}

// For a flyer, it's the event's host club that counts, and not its co-hosts.
func TestFlyerNeedsAVerifiedHost(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	// Cooking hosts the festival with Drama and Art. Of those, only Art is verified.
	verify(api, apitest.Art)
	for _, path := range []string{"/auth/events/4/thumbnails", "/clubs/7/events/4/thumbnails/confirm"} {
		for _, student := range []string{apitest.Maria, apitest.James, apitest.Olivia} {
			api.Send(student, "POST", path, `{"filename": "new.file", "mimetype": "image/png", "size": 2048}`).WantError(403, hostNotVerified)
			api.Send(student, "POST", path, `{}`).WantError(403, hostNotVerified)
		}
		api.Send(apitest.Kelly, "POST", path, `{}`).WantError(403, notEventsClub)
	}

	// Now only the host is.
	verify(api, apitest.Cooking)
	unverify(api, apitest.Art)
	link := signFlyer(api, apitest.Olivia, apitest.Festival)
	confirmFlyer(api, apitest.Olivia, apitest.Art, apitest.Festival, link.body("image/png")).Want(200, flyerSaved(apitest.Festival, link))
}

// A club that loses its verification keeps its images. It just can't change them.
func TestLosingVerification(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	// Both links are from before, and both files are uploaded.
	logo := sign(api, apitest.Kelly, "/clubs/2/thumbnails", "image/png", "clubs/2/thumbnails/", ".png")
	api.Files.Put(logo.ObjectKey)
	flyer := signFlyer(api, apitest.Kelly, apitest.Kickoff)
	unverify(api, apitest.GWC)
	api.Send(apitest.Kelly, "POST", "/clubs/2/thumbnails", `{}`).WantError(403, clubNotVerified)
	api.Send(apitest.Kelly, "POST", "/clubs/2/thumbnails/confirm", logo.body("image/png")).WantError(403, clubNotVerified)
	api.Send(apitest.Kelly, "POST", "/auth/events/1/thumbnails", `{}`).WantError(403, hostNotVerified)
	confirmFlyer(api, apitest.Kelly, apitest.GWC, apitest.Kickoff, flyer.body("image/png")).WantError(403, hostNotVerified)

	// Its event can still be edited, and everything it shows is still there.
	api.Send(apitest.Kelly, "PATCH", "/auth/events/1", `{"event": {"title": "Kickoff"}}`).Read(&struct{}{})
	var club struct{ Club struct{ ThumbnailURL string } }
	var event struct {
		Event struct {
			ThumbnailURL string
			Images       []string
		}
	}
	api.Get("", "/clubs/2").Read(&club)
	api.Get("", "/events/1").Read(&event)
	got := append([]string{club.Club.ThumbnailURL, event.Event.ThumbnailURL}, event.Event.Images...)
	want := []string{
		"https://images.test/clubs/2/thumbnails/" + gwcLogo + ".png",
		"https://images.test/events/1/thumbnails/" + kickoffFlyer + ".jpg",
		"https://images.test/events/1/images/a0000000-0000-0000-0000-000000000004.jpg",
		"https://images.test/events/1/images/a0000000-0000-0000-0000-000000000005.jpg",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the logo, the flyer and the photos are %q\nwant %q", got, want)
	}

	// Once it's verified again, the same files can still be confirmed.
	verify(api, apitest.GWC)
	api.Send(apitest.Kelly, "POST", "/clubs/2/thumbnails/confirm", logo.body("image/png")).Want(200, logoSaved(apitest.GWC, logo))
	confirmFlyer(api, apitest.Kelly, apitest.GWC, apitest.Kickoff, flyer.body("image/png")).Want(200, flyerSaved(apitest.Kickoff, flyer))
}
