package events

import (
	"context"
	"fmt"
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Update is PATCH /auth/events/{eventId}. It changes the fields that are sent and leaves
// the rest. Sending a status is how an event is posted or cancelled.
func (e Endpoints) Update(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	id, err := web.ID(r, "eventId")
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := RequireManager(ctx, e.DB, caller.ID, id); err != nil {
		return err
	}
	var body body
	if err := web.ReadJSON(w, r, &body); err != nil {
		return err
	}
	err = e.DB.WithTx(ctx, func(tx *client.Tx) error {
		before, err := Lock(ctx, tx, id)
		if err != nil {
			return err
		}
		after := before
		problems := body.apply(&after)
		known := after.Status == "draft" || after.Status == "posted" || after.Status == "cancelled"
		problems.Check(known, "status", "must be draft, posted or cancelled")
		if err := problems.Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, client.NewQuery("events/update/UPDATE_event.sql",
			after.Title, after.Location, after.RSVPLink, after.StartDate, after.EndDate, after.Timezone, id)); err != nil {
			return err
		}
		if body.Description.Sent() {
			if _, err := tx.Exec(ctx, client.NewQuery("events/update/UPSERT_event_description.sql", id, after.Description)); err != nil {
				return err
			}
		}
		if body.Associates.Sent() {
			if _, err := tx.Exec(ctx, client.NewQuery("events/update/DELETE_event_associates.sql", id)); err != nil {
				return err
			}
			if err := linkAssociates(ctx, tx, after); err != nil {
				return err
			}
		}
		action := audit.Updated
		if after.Status != before.Status {
			if err := setStatus(ctx, tx, id, before.Status, after.Status); err != nil {
				return err
			}
			action = after.Status // audit.Posted or audit.Cancelled
		}
		return Record(ctx, tx, caller.ID, action, &before, after)
	})
	if err != nil {
		return err
	}
	return e.writeEvent(w, r, "updated", id, false)
}

// setStatus posts or cancels an event. The SQL knows which changes are allowed: it leaves
// the event alone unless its status is one that the new one can follow. Nothing goes back
// to being a draft.
func setStatus(ctx context.Context, tx *client.Tx, event int, from, to string) error {
	statement := map[string]string{
		"posted":    "events/update/UPDATE_event_status_posted.sql",
		"cancelled": "events/update/UPDATE_event_status_cancelled.sql",
	}[to]
	var rows int64
	if statement != "" {
		changed, err := tx.Exec(ctx, client.NewQuery(statement, event))
		if err != nil {
			return err
		}
		if rows, err = changed.RowsAffected(); err != nil {
			return err
		}
	}
	if rows == 0 {
		return web.Invalid(web.FieldError{Field: "status", Message: fmt.Sprintf("can't change from %s to %s", from, to)})
	}
	return nil
}
