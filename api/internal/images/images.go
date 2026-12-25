// Package images serves the uploads of club logos and event flyers. The bytes never pass
// through the API. A browser asks for a link, uploads the file to storage itself, and then
// confirms it, which is when the club or the event starts to show it. The contracts are in
// api/endpoints/images.md.
package images

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"regexp"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/storage"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Endpoints is what the image endpoints need.
type Endpoints struct {
	DB    *client.Client
	Files storage.Files
}

// endings are the types that can be uploaded, each with the ending its files get. Every
// browser shows these. SVG isn't one of them, because an SVG can hold scripts.
var endings = map[string]string{
	"image/gif":  ".gif",
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

const (
	maxSize    = 5 * 1024 * 1024 // bytes in a file: 5 MB
	maxAltText = 1000            // characters in the alt_text column
)

// file is an image in storage, or one that's about to be there.
type file struct {
	id       string
	key      string // where it is in storage: its folder, id and ending
	name     string // what it was called on someone's computer
	mimetype string
	altText  *string
}

// body is what both steps of an upload take. The size is only for the first, and what
// follows it only for the second.
type body struct {
	Filename  web.Field[string] `json:"filename"`
	Mimetype  web.Field[string] `json:"mimetype"`
	Size      web.Field[int64]  `json:"size"`
	ImageID   web.Field[string] `json:"imageId"`
	ObjectKey web.Field[string] `json:"objectKey"`
	AltText   web.Field[string] `json:"altText"`
}

// file returns what the body says about the file itself, and what's wrong with it.
func (b body) file() (f file, problems web.Problems) {
	name, _ := web.ReadText(b.Filename, "filename", web.MaxLine, &problems)
	problems.Check(name != nil, "filename", "is required")
	if name != nil {
		f.name = *name
	}
	f.mimetype, _ = b.Mimetype.Read("mimetype", &problems)
	problems.Check(endings[f.mimetype] != "", "mimetype", "must be image/gif, image/jpeg, image/png or image/webp")
	return f, problems
}

// sign is the first step: a link to upload one file into a folder of the storage, such as
// clubs/2/thumbnails/.
func (e Endpoints) sign(w http.ResponseWriter, r *http.Request, folder string) error {
	var body body
	if err := web.ReadJSON(w, r, &body); err != nil {
		return err
	}
	file, problems := body.file()
	size, _ := body.Size.Read("size", &problems)
	problems.Check(size >= 1, "size", "must be the file's size in bytes, and at least 1")
	problems.Check(size <= maxSize, "size", "must be at most 5 MB")
	if err := problems.Err(); err != nil {
		return err
	}
	file.id = newID()
	file.key = folder + file.id + endings[file.mimetype]
	link, err := e.Files.UploadURL(r.Context(), file.key, file.mimetype, size)
	if err != nil {
		return err
	}
	return web.JSON(w, struct {
		UploadURL string `json:"uploadUrl"`
		ImageID   string `json:"imageId"`
		ObjectKey string `json:"objectKey"`
	}{link, file.id, file.key})
}

// uploaded starts the second step. It reads which file was uploaded, and checks that it's
// one from this folder and that it's really there. The key says the type too, and its link
// took no other type or size, so none of this is left to the browser's word.
func (e Endpoints) uploaded(w http.ResponseWriter, r *http.Request, folder string) (file, error) {
	var body body
	if err := web.ReadJSON(w, r, &body); err != nil {
		return file{}, err
	}
	file, problems := body.file()
	file.id, _ = body.ImageID.Read("imageId", &problems)
	file.key, _ = body.ObjectKey.Read("objectKey", &problems)
	file.altText, _ = web.ReadText(body.AltText, "altText", maxAltText, &problems)
	problems.Check(uuid.MatchString(file.id), "imageId", "must be the one that came with the upload link")
	problems.Check(file.key == folder+file.id+endings[file.mimetype], "objectKey", "must be the one that came with the upload link")
	if err := problems.Err(); err != nil {
		return file, err
	}
	exists, err := e.Files.Exists(r.Context(), file.key)
	if err != nil {
		return file, err
	}
	problems.Check(exists, "objectKey", "has no file yet, so upload it first")
	return file, problems.Err()
}

// is says whether the file is the one a club or an event already shows. Then there's
// nothing to do: the browser only asked twice.
func (f file) is(current *string) bool { return current != nil && *current == f.id }

// save stores the file's details, with the club it belongs to and who uploaded it.
func (f file) save(ctx context.Context, tx *client.Tx, club *int, student, purpose string) error {
	_, err := tx.Exec(ctx, client.NewQuery("images/create/INSERT_image.sql",
		f.id, club, student, purpose, f.key, f.name, f.mimetype, f.altText))
	if client.Violates(err, "images.PRIMARY") {
		return web.Conflict("This upload was saved before, and has been replaced since. Upload the file again.")
	}
	return err
}

// release lets go of the file that a new one replaced, if there was one. It's soft-deleted,
// unless something else still shows it.
func release(ctx context.Context, tx *client.Tx, old *string) error {
	if old == nil {
		return nil
	}
	_, err := tx.Exec(ctx, client.NewQuery("images/release/UPDATE_image_soft_delete_if_unused.sql", *old))
	return err
}

var uuid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// newID makes a random UUID, of version 4.
func newID() string {
	var id [16]byte
	rand.Read(id[:]) // it never fails: Go stops the program first
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}
