package events

import (
	"context"
	"fmt"
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/clubs"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Create is POST /clubs/{clubId}/events. The event is a draft unless the body says
// "posted".
func (e Endpoints) Create(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	club, err := web.ID(r, "clubId")
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := clubs.RequireManager(ctx, e.DB, caller.ID, club); err != nil {
		return err
	}
	var body body
	if err := web.ReadJSON(w, r, &body); err != nil {
		return err
	}
	event := Version{OwnerID: &club, Timezone: newYork.String(), Status: "draft", Associates: []int{}}
	problems := body.apply(&event)
	problems.Check(event.Status == "draft" || event.Status == "posted", "status", "must be draft or posted")
	if err := problems.Err(); err != nil {
		return err
	}
	err = e.DB.WithTx(ctx, func(tx *client.Tx) error {
		added, err := tx.Exec(ctx, client.NewQuery("events/create/INSERT_event.sql",
			caller.ID, event.Title, event.Location, event.RSVPLink, event.Status, event.StartDate, event.EndDate, event.Timezone))
		if err != nil {
			return err
		}
		id, err := added.LastInsertId()
		if err != nil {
			return err
		}
		event.ID = int(id)
		if event.Description != nil {
			if _, err := tx.Exec(ctx, client.NewQuery("events/create/INSERT_event_description.sql", id, event.Description)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, client.NewQuery("events/create/INSERT_event_club_link.sql", id, club, true)); err != nil {
			return err
		}
		if err := linkAssociates(ctx, tx, event); err != nil {
			return err
		}
		return Record(ctx, tx, caller.ID, audit.Created, nil, event)
	})
	if err != nil {
		return err
	}
	return web.JSON(w, struct {
		Message string `json:"message"`
		EventID int    `json:"eventId"`
	}{"Successfully inserted event into database", event.ID})
}

// linkAssociates links an event to its co-hosts.
func linkAssociates(ctx context.Context, tx *client.Tx, event Version) error {
	for _, club := range event.Associates {
		_, err := tx.Exec(ctx, client.NewQuery("events/create/INSERT_event_club_link.sql", event.ID, club, false))
		if client.Violates(err, "fk_events_to_clubs_club") {
			return web.Invalid(web.FieldError{Field: "associates", Message: fmt.Sprintf("there's no club with id %d", club)})
		}
		if err != nil {
			return err
		}
	}
	return nil
}
