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
	gwcLogo    = "a0000000-0000-0000-0000-000000000001"
	notManager = "Only the club's e-board and owners can do this"

	// What the seed's history already says about GWC.
	gwcLogoChanged = `{
		"action": "updated", "label": "Girls Who Code @ Hunter", "actor": "11111111-1111-1111-1111-111111111111", "role": "owner", "clubs": [2],
		"old": {"thumbnailId": "a0000000-0000-0000-0000-000000000009"}, "new": {"thumbnailId": "a0000000-0000-0000-0000-000000000001"}
	}`
)

// newLogo goes through both steps, with the upload between them.
func newLogo(api *apitest.API, student string, club int, mimetype, ending string) (upload, apitest.Response) {
	api.Helper()
	path := fmt.Sprintf("/clubs/%d/thumbnails", club)
	link := sign(api, student, path, mimetype, path[1:]+"/", ending)
	api.Files.Put(link.ObjectKey)
	return link, api.Send(student, "POST", path+"/confirm", link.body(mimetype))
}

func logoSaved(club int, link upload) string {
	return fmt.Sprintf(`{"message": "Logo saved", "clubId": %d, "thumbnailUrl": "https://images.test/%s"}`, club, link.ObjectKey)
}

func TestLogo(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	logoOf := func(club int) (url string) {
		t.Helper()
		var got struct{ Club struct{ ThumbnailURL string } }
		api.Get("", fmt.Sprintf("/clubs/%d", club)).Read(&got)
		return got.Club.ThumbnailURL
	}

	// The club shows the old logo until the new one is confirmed.
	first := sign(api, apitest.Anthony, "/clubs/2/thumbnails", "image/jpeg", "clubs/2/thumbnails/", ".jpg")
	api.Files.Put(first.ObjectKey)
	if got, want := logoOf(apitest.GWC), "https://images.test/clubs/2/thumbnails/"+gwcLogo+".png"; got != want {
		t.Errorf("before the confirm, the logo is %s, want %s", got, want)
	}
	confirm := func(link upload) apitest.Response {
		return api.Send(apitest.Anthony, "POST", "/clubs/2/thumbnails/confirm", link.body("image/jpeg"))
	}
	confirm(first).Want(200, logoSaved(apitest.GWC, first))
	if got, want := logoOf(apitest.GWC), "https://images.test/"+first.ObjectKey; got != want {
		t.Errorf("the logo is %s, want %s", got, want)
	}
	wantImage(api, first.ImageID, image{
		Club: apitest.GWC, Uploader: apitest.Anthony, Purpose: "club-thumbnail", Key: first.ObjectKey, Filename: "new.file", Mimetype: "image/jpeg",
	})
	// Nothing else shows the old file, so it's soft-deleted.
	if got := deleted(api, gwcLogo, first.ImageID); !reflect.DeepEqual(got, []bool{true, false}) {
		t.Errorf("deleted, old and new = %v", got)
	}

	// Confirming it again gives the same answer and changes nothing. Once it has been
	// replaced, it can't come back.
	confirm(first).Want(200, logoSaved(apitest.GWC, first))
	second, response := newLogo(api, apitest.Kelly, apitest.GWC, "image/png", ".png")
	response.Want(200, logoSaved(apitest.GWC, second))
	confirm(first).WantError(409, "This upload was saved before, and has been replaced since. Upload the file again.")
	if got := deleted(api, first.ImageID, second.ImageID); !reflect.DeepEqual(got, []bool{true, false}) {
		t.Errorf("deleted, first and second = %v", got)
	}
	api.WantHistory(audit.Club, apitest.GWC, gwcLogoChanged, fmt.Sprintf(`{
		"action": "updated", "label": "Girls Who Code @ Hunter", "actor": "44444444-4444-4444-4444-444444444444", "role": "eboard", "clubs": [2],
		"old": {"thumbnailId": "%s"}, "new": {"thumbnailId": "%s"}
	}`, gwcLogo, first.ImageID), fmt.Sprintf(`{
		"action": "updated", "label": "Girls Who Code @ Hunter", "actor": "11111111-1111-1111-1111-111111111111", "role": "owner", "clubs": [2],
		"old": {"thumbnailId": "%s"}, "new": {"thumbnailId": "%s"}
	}`, first.ImageID, second.ImageID))

	// The New club form: the club first, then its logo.
	api.Send(apitest.Newcomer, "POST", "/clubs", `{"club": {"name": "Chess Club"}}`).Want(200, `{"message": "Successfully inserted club into database", "clubId": 10}`)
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

func TestLogoRefusals(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	link := sign(api, apitest.Kelly, "/clubs/2/thumbnails", "image/png", "clubs/2/thumbnails/", ".png")
	api.Files.Put(link.ObjectKey)
	good := link.body("image/png")

	// Who can do either step.
	for _, step := range []string{"", "/confirm"} {
		api.Send("", "POST", "/clubs/2/thumbnails"+step, good).WantError(401, "Missing or invalid token")
		// A member, an owner of another club, and an admin. It's 403 whatever they send.
		for _, student := range []string{apitest.Li, apitest.David, apitest.Fatima} {
			api.Send(student, "POST", "/clubs/2/thumbnails"+step, good).WantError(403, notManager)
			api.Send(student, "POST", "/clubs/2/thumbnails"+step, `{}`).WantError(403, notManager)
		}
		api.Send(apitest.Kelly, "POST", "/clubs/999/thumbnails"+step, good).WantError(404, "Club with id 999 not found")
		api.Send(apitest.Kelly, "POST", "/clubs/gwc/thumbnails"+step, good).WantError(400, "clubId must be a positive integer")
	}

	// What can be confirmed: a file from this club's folder, that's there.
	const another = "must be the one that came with the upload link"
	confirm := func(body string) apitest.Response {
		return api.Send(apitest.Kelly, "POST", "/clubs/2/thumbnails/confirm", body)
	}
	confirm(`{}`).WantInvalid(
		"filename", "is required",
		"mimetype", "must be image/gif, image/jpeg, image/png or image/webp",
		"imageId", another,
		"objectKey", another,
	)
	confirm(api.With(good, fmt.Sprintf(`{"filename": "%s", "altText": "%s"}`, strings.Repeat("é", 256), strings.Repeat("é", 1001)))).WantInvalid(
		"filename", "must be at most 255 characters",
		"altText", "must be at most 1000 characters",
	)
	confirm(api.With(good, `{"imageId": "a0000000-0000-0000-0000-000000000001"}`)).WantInvalid("objectKey", another)
	confirm(api.With(good, `{"mimetype": "image/jpeg"}`)).WantInvalid("objectKey", another)
	for _, key := range []string{
		"clubs/3/thumbnails/" + link.ImageID + ".png",  // another club's folder
		"events/2/thumbnails/" + link.ImageID + ".png", // an event's
		"/" + link.ObjectKey, link.ObjectKey + "x", "../" + link.ObjectKey, "",
	} {
		api.Files.Put(key)
		confirm(api.With(good, fmt.Sprintf(`{"objectKey": "%s"}`, key))).WantInvalid("objectKey", another)
	}
	confirm(api.With(good, `{"imageId": "x", "objectKey": "clubs/2/thumbnails/x.png"}`)).WantInvalid("imageId", another)
	missing := sign(api, apitest.Kelly, "/clubs/2/thumbnails", "image/png", "clubs/2/thumbnails/", ".png")
	confirm(missing.body("image/png")).WantInvalid("objectKey", "has no file yet, so upload it first")

	// None of that changed the club.
	if got := deleted(api, gwcLogo); !reflect.DeepEqual(got, []bool{false}) {
		t.Error("the logo was deleted")
	}
	api.WantHistory(audit.Club, apitest.GWC, gwcLogoChanged)
}

// Nobody can say whether the file is there, so nothing changes and it can be tried again.
func TestLogoWhileStorageIsDown(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	api.Files.Stop()
	link := sign(api, apitest.Kelly, "/clubs/2/thumbnails", "image/png", "clubs/2/thumbnails/", ".png")
	api.Send(apitest.Kelly, "POST", "/clubs/2/thumbnails/confirm", link.body("image/png")).WantError(500, "Internal server error")
	api.WantHistory(audit.Club, apitest.GWC, gwcLogoChanged)
}

// Several managers change a club's logo at the same moment. The last one stays, and every
// file it replaced is released.
func TestLogosAtOnce(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	links := make([]upload, 8)
	ids := []string{gwcLogo}
	for i := range links {
		links[i] = sign(api, apitest.Kelly, "/clubs/2/thumbnails", "image/png", "clubs/2/thumbnails/", ".png")
		api.Files.Put(links[i].ObjectKey)
		ids = append(ids, links[i].ImageID)
	}
	confirm := func(link upload) apitest.Response {
		return api.Send(apitest.Kelly, "POST", "/clubs/2/thumbnails/confirm", link.body("image/png"))
	}
	got := apitest.AtOnce(8, func(i int) apitest.Response { return confirm(links[i]) })
	if !reflect.DeepEqual(got, map[int]int{200: 8}) {
		t.Errorf("statuses = %v, want 8 times 200", got)
	}
	left := 0
	for _, gone := range deleted(api, ids...) {
		if !gone {
			left++
		}
	}
	if left != 1 {
		t.Errorf("%d of the logos aren't deleted, want 1", left)
	}
}

// One confirm that's sent several times, as an impatient browser might.
func TestOneLogoAtOnce(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	link := sign(api, apitest.Maria, "/clubs/1/thumbnails", "image/png", "clubs/1/thumbnails/", ".png")
	api.Files.Put(link.ObjectKey)
	got := apitest.AtOnce(5, func(int) apitest.Response {
		return api.Send(apitest.Maria, "POST", "/clubs/1/thumbnails/confirm", link.body("image/png"))
	})
	if !reflect.DeepEqual(got, map[int]int{200: 5}) {
		t.Errorf("statuses = %v, want 5 times 200", got)
	}
	api.WantHistory(audit.Club, apitest.Cooking, fmt.Sprintf(`{
		"action": "updated", "label": "Cooking Club", "actor": "55555555-5555-5555-5555-555555555555", "role": "owner", "clubs": [1],
		"old": {"thumbnailId": null}, "new": {"thumbnailId": "%s"}
	}`, link.ImageID))
}
