// Package clubs serves the club endpoints. The contracts are in api/endpoints/clubs.md.
package clubs

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/storage"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Endpoints is what the club endpoints need.
type Endpoints struct {
	DB    *client.Client
	Files storage.Files
}

// Club is a club as the lists return it.
type Club struct {
	ID           int             `json:"id" db:"id"`
	Name         string          `json:"name" db:"name"`
	ThumbnailURL *string         `json:"thumbnailUrl,omitempty" db:"thumbnail_url"` // the logo
	Description  *string         `json:"description" db:"description"`
	Tags         json.RawMessage `json:"tags" db:"tags"` // a JSON list, straight from the database
	MemberCount  int             `json:"memberCount" db:"member_count"`
	Verified     bool            `json:"verified" db:"verified"`
}

// Detail is a club as its own page shows it.
type Detail struct {
	Club
	WebsiteURL *string `json:"website_url" db:"website_url"`
}

// signLogo turns the logo's place in the bucket, which the queries return, into a link.
func (c *Club) signLogo(ctx context.Context, files storage.Files) (err error) {
	c.ThumbnailURL, err = storage.ReadURL(ctx, files, c.ThumbnailURL)
	return err
}

// NotFound is the answer for a club that isn't there.
func NotFound(id int) error { return web.NotFound("Club with id %d not found", id) }

// RequireExists returns NotFound unless the club is there.
func RequireExists(ctx context.Context, db client.Runner, id int) error {
	var exists bool
	if err := db.Get(ctx, &exists, client.NewQuery("clubs/get/EXISTS_club.sql", id)); err != nil {
		return err
	}
	if !exists {
		return NotFound(id)
	}
	return nil
}

// RequireManager lets a club's e-board and owners through. An unknown club is a 404, and
// anyone else gets a 403: admins too, since being one gives no rights over a club.
func RequireManager(ctx context.Context, db client.Runner, student string, club int) error {
	if err := RequireExists(ctx, db, club); err != nil {
		return err
	}
	var manager bool
	if err := db.Get(ctx, &manager, client.NewQuery("authorization/clubs/can_manage/IS_student_authorized_club.sql", student, club)); err != nil {
		return err
	}
	if !manager {
		return web.Forbidden("Only the club's e-board and owners can do this")
	}
	return nil
}

// VerifiedOnly reads the verified parameter of the public lists. Anyone can create a
// club, so the lists leave out unverified ones unless they're asked for: decision 17 in
// api/README.md.
func VerifiedOnly(r *http.Request) (bool, error) {
	query, err := web.Query(r)
	if err != nil {
		return false, err
	}
	switch {
	case !query.Has("verified") || query.Get("verified") == "true":
		return true, nil
	case query.Get("verified") == "all":
		return false, nil
	default:
		return false, web.BadRequest("Invalid verified. Use true or all.")
	}
}
