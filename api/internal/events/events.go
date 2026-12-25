// Package events serves the event endpoints. The contracts are in api/endpoints/:
// events.md, club-events.md and event-management.md.
package events

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/storage"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Endpoints is what the event endpoints need.
type Endpoints struct {
	DB    *client.Client
	Files storage.Files
}

// Event is an event as the lists return it: the "proposed event object" in events.md.
type Event struct {
	ID           int       `json:"id"`
	AuthorID     *string   `json:"authorId"` // null once the author's account is gone
	ThumbnailID  *string   `json:"thumbnailId,omitempty"`
	ThumbnailURL *string   `json:"thumbnailUrl,omitempty"` // the flyer
	AltText      *string   `json:"altText,omitempty"`
	Title        string    `json:"title"`
	Location     *string   `json:"location"` // null only on drafts
	RSVPLink     *string   `json:"rsvpLink"`
	Status       string    `json:"status"`
	StartDate    time.Time `json:"startDate"`
	EndDate      time.Time `json:"endDate"`
	Timezone     string    `json:"timezone"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	Description  *string   `json:"description"`
	ImageCount   int       `json:"imageCount"` // photos, without the flyer
	Owners       Owners    `json:"owners"`
}

// Detail is an event as its own page shows it, with links to its photos.
type Detail struct {
	Event
	Images []string `json:"images"`
}

// Owners are the clubs behind an event: the one that owns it, and its co-hosts.
type Owners struct {
	Owner      *Host  `json:"owner"` // null if no club owns it any more
	Associates []Host `json:"associates"`
}

// Host is a club as an event shows it.
type Host struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	ThumbnailURL *string `json:"thumbnailUrl,omitempty"` // the logo
}

// row is a row of the event_details view, which every event read selects from.
type row struct {
	ID                 int       `db:"id"`
	AuthorID           *string   `db:"fk_author_id"`
	ThumbnailID        *string   `db:"fk_thumbnail_id"`
	ThumbnailObjectKey *string   `db:"thumbnail_object_key"`
	AltText            *string   `db:"alt_text"`
	Title              string    `db:"title"`
	Location           *string   `db:"location"`
	RSVPLink           *string   `db:"rsvp_link"`
	Status             string    `db:"status"`
	StartDate          time.Time `db:"start_date"`
	EndDate            time.Time `db:"end_date"`
	Timezone           string    `db:"timezone"`
	CreatedAt          time.Time `db:"created_at"`
	UpdatedAt          time.Time `db:"updated_at"`
	Description        *string   `db:"description"`
	ImageCount         int       `db:"image_count"`
	OwnerClubID        *int      `db:"owner_club_id"`
	OwnerClubName      *string   `db:"owner_club_name"`
	OwnerLogoObjectKey *string   `db:"owner_logo_object_key"`
	Associates         []byte    `db:"associates"` // JSON: [{id, name, logoObjectKey}]
}

// event builds the event object out of a row. The row has places in the bucket where the
// object has links.
func (row row) event(ctx context.Context, files storage.Files) (Event, error) {
	event := Event{
		ID: row.ID, AuthorID: row.AuthorID, ThumbnailID: row.ThumbnailID, AltText: row.AltText,
		Title: row.Title, Location: row.Location, RSVPLink: row.RSVPLink, Status: row.Status,
		StartDate: row.StartDate, EndDate: row.EndDate, Timezone: row.Timezone,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		Description: row.Description, ImageCount: row.ImageCount,
	}
	var err error
	if event.ThumbnailURL, err = storage.ReadURL(ctx, files, row.ThumbnailObjectKey); err != nil {
		return Event{}, err
	}
	if row.OwnerClubID != nil && row.OwnerClubName != nil {
		logo, err := storage.ReadURL(ctx, files, row.OwnerLogoObjectKey)
		if err != nil {
			return Event{}, err
		}
		event.Owners.Owner = &Host{*row.OwnerClubID, *row.OwnerClubName, logo}
	}
	var associates []struct {
		ID            int
		Name          string
		LogoObjectKey *string
	}
	if err := json.Unmarshal(row.Associates, &associates); err != nil {
		return Event{}, fmt.Errorf("event %d's associates: %w", row.ID, err)
	}
	event.Owners.Associates = []Host{} // so that none is [], not null
	for _, club := range associates {
		logo, err := storage.ReadURL(ctx, files, club.LogoObjectKey)
		if err != nil {
			return Event{}, err
		}
		event.Owners.Associates = append(event.Owners.Associates, Host{club.ID, club.Name, logo})
	}
	// The view promises no order, and a changing one would make pages flicker.
	slices.SortFunc(event.Owners.Associates, func(a, b Host) int { return cmp.Compare(a.ID, b.ID) })
	return event, nil
}

// RequireManager lets through the e-board and owners of every club linked to an event, the
// co-hosts' too. An unknown or deleted event is a 404, and anyone else gets a 403: being an
// admin or the event's author gives no rights over it.
func RequireManager(ctx context.Context, db client.Runner, student string, event int) error {
	var status string
	err := db.Get(ctx, &status, client.NewQuery("events/read/SELECT_event_status.sql", event))
	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(event)
	}
	if err != nil {
		return err
	}
	var manager bool
	if err := db.Get(ctx, &manager, client.NewQuery("authorization/events/can_manage/IS_student_authorized_event.sql", event, student)); err != nil {
		return err
	}
	if !manager {
		return web.Forbidden("Only the e-board and owners of the event's clubs can do this")
	}
	return nil
}
