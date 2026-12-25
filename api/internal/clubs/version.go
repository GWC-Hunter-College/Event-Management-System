package clubs

import (
	"context"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Version is what a club says at one moment: everything about it that can change. Its
// JSON is what the edit history keeps.
type Version struct {
	ID          int      `json:"-"`
	Name        string   `json:"name"`
	WebsiteURL  *string  `json:"websiteUrl"`
	Description *string  `json:"description"`
	Tags        []string `json:"tags"`        // its topics, in the order they were given
	ThumbnailID *string  `json:"thumbnailId"` // its logo
}

// Record adds a change of a club to the edit history. It's the last step of the
// transaction that makes the change. A new club has no version before.
func Record(ctx context.Context, tx *client.Tx, student, action string, before *Version, after Version) error {
	entry := audit.Entry{
		EntityType: audit.Club, EntityID: after.ID, Label: after.Name,
		Action: action, ActorID: student, ClubIDs: []int{after.ID}, New: after,
	}
	if before != nil {
		entry.Old = *before
	}
	return audit.Record(ctx, tx, entry)
}
