package images

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/events"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

func flyerFolder(event int) string { return fmt.Sprintf("events/%d/thumbnails/", event) }

// requireFlyerUploader lets the e-board and owners of an event's clubs through, if the
// club that hosts it is verified. Whether its co-hosts are makes no difference.
func (e Endpoints) requireFlyerUploader(ctx context.Context, student string, event int) error {
	if err := events.RequireManager(ctx, e.DB, student, event); err != nil {
		return err
	}
	var verified bool
	if err := e.DB.Get(ctx, &verified, client.NewQuery("authorization/events/is_host_verified/IS_event_host_verified.sql", event)); err != nil {
		return err
	}
	if !verified {
		return web.Forbidden("Only verified clubs can upload images, and this event's host club isn't verified")
	}
	return nil
}

// SignFlyer is POST /auth/events/{eventId}/thumbnails: a link to upload an event's new
// flyer.
func (e Endpoints) SignFlyer(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	event, err := web.ID(r, "eventId")
	if err != nil {
		return err
	}
	if err := e.requireFlyerUploader(r.Context(), caller.ID, event); err != nil {
		return err
	}
	return e.sign(w, r, flyerFolder(event))
}

// ConfirmFlyer is POST /clubs/{clubId}/events/{eventId}/thumbnails/confirm: the uploaded
// file becomes the event's flyer. The club is any one of the event's.
func (e Endpoints) ConfirmFlyer(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	club, err := web.ID(r, "clubId")
	if err != nil {
		return err
	}
	event, err := web.ID(r, "eventId")
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := e.requireFlyerUploader(ctx, caller.ID, event); err != nil {
		return err
	}
	flyer, err := e.uploaded(w, r, flyerFolder(event))
	if err != nil {
		return err
	}
	err = e.DB.WithTx(ctx, func(tx *client.Tx) error {
		before, err := events.Lock(ctx, tx, event)
		if err != nil {
			return err
		}
		if !slices.Contains(before.Clubs(), club) {
			return events.NotFound(event)
		}
		if flyer.is(before.ThumbnailID) {
			return nil
		}
		if err := flyer.save(ctx, tx, before.OwnerID, caller.ID, "event-thumbnail"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, client.NewQuery("events/thumbnails/confirm/UPDATE_event_thumbnail.sql", flyer.id, event)); err != nil {
			return err
		}
		if err := release(ctx, tx, before.ThumbnailID); err != nil {
			return err
		}
		after := before
		after.ThumbnailID = &flyer.id
		return events.Record(ctx, tx, caller.ID, audit.Updated, &before, after)
	})
	if err != nil {
		return err
	}
	link, err := e.Files.ReadURL(ctx, flyer.key)
	if err != nil {
		return err
	}
	return web.JSON(w, struct {
		Message      string `json:"message"`
		EventID      int    `json:"eventId"`
		ThumbnailURL string `json:"thumbnailUrl"`
	}{"Flyer saved", event, link})
}
