package events

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Version is what an event says at one moment: everything about it that can change. Its
// JSON is what the edit history keeps, under the names the API uses.
type Version struct {
	ID          int       `json:"-" db:"id"`
	OwnerID     *int      `json:"-" db:"owner_club_id"` // the club that owns it, or nil if none does any more
	Title       *string   `json:"title" db:"title"`
	Location    *string   `json:"location" db:"location"`
	RSVPLink    *string   `json:"rsvpLink" db:"rsvp_link"`
	StartDate   time.Time `json:"startDate" db:"start_date"`
	EndDate     time.Time `json:"endDate" db:"end_date"`
	Timezone    string    `json:"timezone" db:"timezone"`
	Status      string    `json:"status" db:"status"`
	Description *string   `json:"description" db:"description"`
	Associates  clubIDs   `json:"associates" db:"associate_club_ids"` // its co-hosts, never nil
	ThumbnailID *string   `json:"thumbnailId" db:"fk_thumbnail_id"`
}

// clubIDs is a sorted list of clubs.
type clubIDs []int

// Scan reads the JSON array that a query returns, which can be in any order.
func (c *clubIDs) Scan(column any) error {
	text, ok := column.([]byte)
	if !ok {
		return fmt.Errorf("club ids: got %T, want JSON", column)
	}
	err := json.Unmarshal(text, c)
	slices.Sort(*c)
	return err
}

// Lock reads an event inside a transaction, and keeps others from changing it until the
// transaction ends. Otherwise, of two updates at once, one could undo the other.
func Lock(ctx context.Context, tx *client.Tx, id int) (Version, error) {
	var event Version
	err := tx.Get(ctx, &event, client.NewQuery("events/update/SELECT_event_for_update.sql", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Version{}, NotFound(id)
	}
	return event, err
}

// Clubs returns the event's owner and its co-hosts.
func (v Version) Clubs() []int {
	if v.OwnerID == nil {
		return v.Associates
	}
	return append([]int{*v.OwnerID}, v.Associates...)
}

// Record adds a change of an event to the edit history. It's the last step of the
// transaction that makes the change. A new event has no version before.
func Record(ctx context.Context, tx *client.Tx, student, action string, before *Version, after Version) error {
	entry := audit.Entry{
		EntityType: audit.Event, EntityID: after.ID, Label: *after.Title,
		Action: action, ActorID: student, ClubIDs: after.Clubs(), New: after,
	}
	if before != nil {
		entry.Old = *before
		entry.ClubIDs = append(entry.ClubIDs, before.Clubs()...)
	}
	return audit.Record(ctx, tx, entry)
}
