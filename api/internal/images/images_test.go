package images_test

import (
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
)

// upload is what the first step answers.
type upload struct{ UploadURL, ImageID, ObjectKey string }

// body is what the second step takes, for the file that this link was for.
func (u upload) body(mimetype string) string {
	return fmt.Sprintf(`{"filename": "new.file", "mimetype": "%s", "imageId": "%s", "objectKey": "%s"}`, mimetype, u.ImageID, u.ObjectKey)
}

var randomUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// sign asks for a link to upload a file, and checks that it's for one in this folder.
func sign(api *apitest.API, student, path, mimetype, folder, ending string) upload {
	api.Helper()
	var got upload
	response := api.Send(student, "POST", path, fmt.Sprintf(`{"filename": "new.file", "mimetype": "%s", "size": 2048}`, mimetype))
	response.Read(&got)
	if !randomUUID.MatchString(got.ImageID) {
		api.Errorf("imageId = %q, want a random UUID", got.ImageID)
	}
	response.Want(200, fmt.Sprintf(`{"uploadUrl": "https://images.test/%[1]s?upload=%[2]s&size=2048", "imageId": "%[3]s", "objectKey": "%[1]s"}`,
		folder+got.ImageID+ending, url.QueryEscape(mimetype), got.ImageID))
	return got
}

// image is a file's row in the database.
type image struct {
	Club                                       int
	Uploader, Purpose, Key, Filename, Mimetype string
	AltText                                    *string
	Deleted                                    bool
}

func wantImage(api *apitest.API, id string, want image) {
	api.Helper()
	var got image
	err := api.SQL.QueryRow(`SELECT fk_club_id, fk_uploaded_by, purpose, object_key, filename, mimetype, alt_text, deleted_at IS NOT NULL
		FROM images WHERE id = ?`, id).Scan(&got.Club, &got.Uploader, &got.Purpose, &got.Key, &got.Filename, &got.Mimetype, &got.AltText, &got.Deleted)
	if err != nil {
		api.Fatalf("image %s: %v", id, err)
	}
	if !reflect.DeepEqual(got, want) {
		api.Errorf("image %s\n got %+v\nwant %+v", id, got, want)
	}
}

// deleted says which images are soft-deleted.
func deleted(api *apitest.API, ids ...string) []bool {
	api.Helper()
	states := []bool{}
	for _, id := range ids {
		var state bool
		if err := api.SQL.QueryRow("SELECT deleted_at IS NOT NULL FROM images WHERE id = ?", id).Scan(&state); err != nil {
			api.Fatalf("image %s: %v", id, err)
		}
		states = append(states, state)
	}
	return states
}

// Both kinds of upload check the file the same way, so one table covers them.
func TestWhatCanBeUploaded(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	const path, folder = "/clubs/2/thumbnails", "clubs/2/thumbnails/"
	send := func(path, body string) apitest.Response { return api.Send(apitest.Kelly, "POST", path, body) }

	for mimetype, ending := range map[string]string{"image/gif": ".gif", "image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"} {
		sign(api, apitest.Kelly, path, mimetype, folder, ending)
	}
	const wrongType = "must be image/gif, image/jpeg, image/png or image/webp"
	for _, mimetype := range []string{"image/svg+xml", "text/html", "IMAGE/PNG", "image/png; charset=utf-8", ""} {
		send(path, fmt.Sprintf(`{"filename": "a.png", "mimetype": "%s", "size": 2048}`, mimetype)).WantInvalid("mimetype", wrongType)
	}

	// 5 MB is 5 x 1024 x 1024 bytes. The link is for a file of exactly the size that was sent.
	sized := func(size string) apitest.Response {
		return send(path, fmt.Sprintf(`{"filename": "a.png", "mimetype": "image/png", "size": %s}`, size))
	}
	for _, size := range []string{"1", "5242880"} {
		var got upload
		sized(size).Read(&got)
		if want := "https://images.test/" + got.ObjectKey + "?upload=image%2Fpng&size=" + size; got.UploadURL != want {
			t.Errorf("a file of %s bytes: uploadUrl = %q, want %q", size, got.UploadURL, want)
		}
	}
	const notASize = "must be the file's size in bytes, and at least 1"
	for size, want := range map[string]string{
		"5242881": "must be at most 5 MB", "9223372036854775807": "must be at most 5 MB",
		"0": notASize, "-1": notASize, "null": notASize,
		`"2048"`: "has the wrong type", "2048.5": "has the wrong type", "9223372036854775808": "has the wrong type",
	} {
		sized(size).WantInvalid("size", want)
	}

	send(path, `{}`).WantInvalid("filename", "is required", "mimetype", wrongType, "size", notASize)
	send(path, ``).WantError(400, "The body must be a JSON object")
}
