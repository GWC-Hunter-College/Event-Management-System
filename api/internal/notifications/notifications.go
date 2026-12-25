// Package notifications serves the signed-in student's notifications, and sends them. The
// contracts are in api/endpoints/notifications.md.
package notifications

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/storage"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Endpoints is what the notification endpoints need. Each one reads and changes only the
// caller's own.
type Endpoints struct {
	DB    *client.Client
	Files storage.Files
}

// Notification is one item in the list.
type Notification struct {
	ID        int64      `json:"id"` // newer ones have higher ids
	Type      string     `json:"type"`
	CreatedAt time.Time  `json:"createdAt"`
	ReadAt    *time.Time `json:"readAt"` // null until it's read
	Club      Club       `json:"club"`   // who it's from
	Text      string     `json:"text"`
	Link      Link       `json:"link"`
}

// Club is a club as a notification shows it.
type Club struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	ThumbnailURL *string `json:"thumbnailUrl,omitempty"` // the logo
}

// row is a row of the list query. It has what the notification is about, and describe
// writes the text from that. So a title that's edited later is right here too.
type row struct {
	ID                int64      `db:"id"`
	Type              string     `db:"type"`
	CreatedAt         time.Time  `db:"created_at"`
	ReadAt            *time.Time `db:"read_at"`
	ClubID            int        `db:"club_id"`
	ClubName          string     `db:"club_name"`
	ClubLogoObjectKey *string    `db:"club_logo_object_key"`
	AnnouncementID    int        `db:"announcement_id"`
	AnnouncementTitle string     `db:"announcement_title"`
}

// List is GET /me/notifications: the caller's notifications, newest first.
func (e Endpoints) List(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	ctx := r.Context()
	args, err := listArgs(r)
	if err != nil {
		return err
	}
	var rows []row
	query := client.NewQuery("notifications/list/SELECT_my_notifications.sql", append([]any{caller.ID}, args...)...)
	if err := e.DB.Select(ctx, &rows, query); err != nil {
		return err
	}
	notifications := []Notification{} // so that none is [], not null
	for _, row := range rows {
		text, link, known := row.describe()
		if !known {
			continue // a newer version of the API sent it, and this one can't say what it is
		}
		logo, err := storage.ReadURL(ctx, e.Files, row.ClubLogoObjectKey)
		if err != nil {
			return err
		}
		notifications = append(notifications, Notification{
			ID: row.ID, Type: row.Type, CreatedAt: row.CreatedAt, ReadAt: row.ReadAt,
			Club: Club{row.ClubID, row.ClubName, logo}, Text: text, Link: link,
		})
	}
	unread, err := e.countUnread(ctx, caller)
	if err != nil {
		return err
	}
	return web.JSON(w, struct {
		Message       string         `json:"message"`
		UnreadCount   int            `json:"unreadCount"` // of all of them, not only this page
		Notifications []Notification `json:"notifications"`
	}{fmt.Sprintf("Successfully fetched %d notifications", len(notifications)), unread, notifications})
}

// allIDs is higher than any id, for a request that doesn't stop at one.
const allIDs int64 = math.MaxInt64

// listArgs reads the list's parameters, and returns them in the order its query takes
// them: before, unread only, limit.
func listArgs(r *http.Request) ([]any, error) {
	query, err := web.Query(r)
	if err != nil {
		return nil, err
	}
	before := allIDs
	if query.Has("before") {
		if before, err = strconv.ParseInt(query.Get("before"), 10, 64); err != nil || before < 1 {
			return nil, web.BadRequest("Invalid before. Must be a notification's id.")
		}
	}
	unreadOnly := query.Get("unread") == "true"
	if query.Has("unread") && !unreadOnly && query.Get("unread") != "false" {
		return nil, web.BadRequest("Invalid unread. Use true or false.")
	}
	limit := 20
	if query.Has("limit") {
		if limit, err = strconv.Atoi(query.Get("limit")); err != nil || limit < 1 || limit > 50 {
			return nil, web.BadRequest("Invalid limit. Must be between 1 and 50.")
		}
	}
	return []any{before, unreadOnly, limit}, nil
}

// UnreadCount is GET /me/notifications/unread-count, which the pages ask for again and
// again.
func (e Endpoints) UnreadCount(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	return e.writeCount(w, r, caller, "Successfully counted unread notifications")
}

// Mark is PATCH /me/notifications/{notificationId}. It marks one read or unread.
func (e Endpoints) Mark(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	id, err := web.BigID(r, "notificationId")
	if err != nil {
		return err
	}
	var body struct {
		Read web.Field[*bool] `json:"read"`
	}
	if err := web.ReadJSON(w, r, &body); err != nil {
		return err
	}
	var problems web.Problems
	read, _ := body.Read.Read("read", &problems)
	problems.Check(read != nil, "read", "is required")
	if err := problems.Err(); err != nil {
		return err
	}
	ctx := r.Context()
	err = e.DB.WithTx(ctx, func(tx *client.Tx) error {
		// The update can't tell this, because it changes nothing either when the
		// notification was like that already.
		var mine bool
		if err := tx.Get(ctx, &mine, client.NewQuery("notifications/get/EXISTS_my_notification.sql", id, caller.ID)); err != nil {
			return err
		}
		if !mine {
			// Someone else's gets the same answer, so that ids give nothing away.
			return web.NotFound("Notification with id %d not found", id)
		}
		_, err := tx.Exec(ctx, client.NewQuery("notifications/update/UPDATE_notification_read.sql", *read, id, caller.ID))
		return err
	})
	if err != nil {
		return err
	}
	return e.writeCount(w, r, caller, fmt.Sprintf("Successfully updated notification %d", id))
}

// MarkAll is POST /me/notifications/read-all. It marks everything read, or everything up to
// the newest one that the page shows.
func (e Endpoints) MarkAll(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	upTo := allIDs
	if r.ContentLength != 0 { // the body can be left out
		var body struct {
			UpTo web.Field[int64] `json:"upTo"`
		}
		if err := web.ReadJSON(w, r, &body); err != nil {
			return err
		}
		var problems web.Problems
		if id, sent := body.UpTo.Read("upTo", &problems); sent {
			problems.Check(id > 0, "upTo", "must be a positive integer")
			upTo = id
		}
		if err := problems.Err(); err != nil {
			return err
		}
	}
	ctx := r.Context()
	var marked int64
	// One statement, but it can deadlock with a Mark by the same student. WithTx tries again.
	err := e.DB.WithTx(ctx, func(tx *client.Tx) error {
		result, err := tx.Exec(ctx, client.NewQuery("notifications/update/UPDATE_my_notifications_read.sql", caller.ID, upTo))
		if err != nil {
			return err
		}
		marked, err = result.RowsAffected()
		return err
	})
	if err != nil {
		return err
	}
	return e.writeCount(w, r, caller, fmt.Sprintf("Marked %d notifications read", marked))
}

// writeCount answers with a message and the number for the badge.
func (e Endpoints) writeCount(w http.ResponseWriter, r *http.Request, caller auth.Caller, message string) error {
	unread, err := e.countUnread(r.Context(), caller)
	if err != nil {
		return err
	}
	return web.JSON(w, struct {
		Message     string `json:"message"`
		UnreadCount int    `json:"unreadCount"`
	}{message, unread})
}

func (e Endpoints) countUnread(ctx context.Context, caller auth.Caller) (unread int, err error) {
	err = e.DB.Get(ctx, &unread, client.NewQuery("notifications/count/SELECT_my_unread_count.sql", caller.ID))
	return unread, err
}
