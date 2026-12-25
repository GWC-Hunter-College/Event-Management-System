package events

import (
	"context"
	"time"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Version is what an event says at one moment: everything about it that can change. Its
// JSON is what the edit history keeps, under the names the API uses.
type Version struct {
	ID          int       `json:"-"`
	OwnerID     *int      `json:"-"` // the club that owns it, or nil if none does any more
	Title       *string   `json:"title"`
	Location    *string   `json:"location"`
	RSVPLink    *string   `json:"rsvpLink"`
	StartDate   time.Time `json:"startDate"`
	EndDate     time.Time `json:"endDate"`
	Timezone    string    `json:"timezone"`
	Status      string    `json:"status"`
	Description *string   `json:"description"`
	Associates  []int     `json:"associates"` // its co-hosts in order, and never nil
	ThumbnailID *string   `json:"thumbnailId"`
}

// clubs returns the event's owner and its co-hosts.
func (v Version) clubs() []int {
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
		Action: action, ActorID: student, ClubIDs: after.clubs(), New: after,
	}
	if before != nil {
		entry.Old = *before
		entry.ClubIDs = append(entry.ClubIDs, before.clubs()...)
	}
	return audit.Record(ctx, tx, entry)
}
