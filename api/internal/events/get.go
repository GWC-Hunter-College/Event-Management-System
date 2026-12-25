package events

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Get is GET /events/{eventId}. It returns posted and cancelled events, and an unverified
// club's too. Drafts and deleted events don't exist, as far as it says.
func (e Endpoints) Get(w http.ResponseWriter, r *http.Request) error {
	id, err := web.ID(r, "eventId")
	if err != nil {
		return err
	}
	return e.writeEvent(w, r, "fetched", id, true)
}

// GetForManager is GET /auth/events/{eventId}. It returns an event in any status, drafts
// included, to the e-board and owners of its clubs.
func (e Endpoints) GetForManager(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	id, err := web.ID(r, "eventId")
	if err != nil {
		return err
	}
	if err := RequireManager(r.Context(), e.DB, caller.ID, id); err != nil {
		return err
	}
	return e.writeEvent(w, r, "fetched", id, false)
}

// writeEvent answers with one event, and says what was done with it. With publicOnly, only
// a posted or cancelled one.
func (e Endpoints) writeEvent(w http.ResponseWriter, r *http.Request, done string, id int, publicOnly bool) error {
	event, err := e.read(r.Context(), id, publicOnly)
	if err != nil {
		return err
	}
	return web.JSON(w, struct {
		Message string `json:"message"`
		Event   Detail `json:"event"`
	}{fmt.Sprintf("Successfully %s event %d", done, id), event})
}

func (e Endpoints) read(ctx context.Context, id int, publicOnly bool) (Detail, error) {
	var row row
	err := e.DB.Get(ctx, &row, client.NewQuery("events/read/SELECT_event.sql", id, publicOnly))
	if errors.Is(err, sql.ErrNoRows) {
		return Detail{}, NotFound(id)
	}
	if err != nil {
		return Detail{}, err
	}
	event, err := row.event(ctx, e.Files)
	if err != nil {
		return Detail{}, err
	}
	images, err := e.images(ctx, id)
	return Detail{event, images}, err
}

// images returns links to an event's photos, oldest first. The flyer isn't one of them.
func (e Endpoints) images(ctx context.Context, event int) ([]string, error) {
	var rows []struct {
		ID        string  `db:"image_id"`
		Type      string  `db:"mimetype"`
		ObjectKey string  `db:"object_key"`
		AltText   *string `db:"alt_text"`
	}
	if err := e.DB.Select(ctx, &rows, client.NewQuery("events/images/list/SELECT_event_images.sql", event)); err != nil {
		return nil, err
	}
	links := []string{} // so that none is [], not null
	for _, row := range rows {
		link, err := e.Files.ReadURL(ctx, row.ObjectKey)
		if err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, nil
}

// NotFound is the answer for an event that isn't there, or that the caller can't see.
func NotFound(id int) error { return web.NotFound("No events found with eventId %d", id) }
