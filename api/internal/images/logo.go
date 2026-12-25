package images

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

func logoFolder(club int) string { return fmt.Sprintf("clubs/%d/thumbnails/", club) }

// requireLogoUploader lets a verified club's e-board and owners through. A club that loses
// its verification keeps its logo. It just can't change it.
func (e Endpoints) requireLogoUploader(ctx context.Context, student string, club int) error {
	if err := clubs.RequireManager(ctx, e.DB, student, club); err != nil {
		return err
	}
	var verified bool
	if err := e.DB.Get(ctx, &verified, client.NewQuery("authorization/clubs/is_verified/IS_club_verified.sql", club)); err != nil {
		return err
	}
	if !verified {
		return web.Forbidden("Only verified clubs can upload images")
	}
	return nil
}

// SignLogo is POST /clubs/{clubId}/thumbnails: a link to upload a club's new logo.
func (e Endpoints) SignLogo(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	club, err := web.ID(r, "clubId")
	if err != nil {
		return err
	}
	if err := e.requireLogoUploader(r.Context(), caller.ID, club); err != nil {
		return err
	}
	return e.sign(w, r, logoFolder(club))
}

// ConfirmLogo is POST /clubs/{clubId}/thumbnails/confirm: the uploaded file becomes the
// club's logo.
func (e Endpoints) ConfirmLogo(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	club, err := web.ID(r, "clubId")
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err := e.requireLogoUploader(ctx, caller.ID, club); err != nil {
		return err
	}
	logo, err := e.uploaded(w, r, logoFolder(club))
	if err != nil {
		return err
	}
	err = e.DB.WithTx(ctx, func(tx *client.Tx) error {
		before, err := clubs.LockLogo(ctx, tx, club)
		if err != nil || logo.is(before.ThumbnailID) {
			return err
		}
		if err := logo.save(ctx, tx, &club, caller.ID, "club-thumbnail"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, client.NewQuery("clubs/thumbnails/confirm/UPDATE_club_logo.sql", logo.id, club)); err != nil {
			return err
		}
		if err := release(ctx, tx, before.ThumbnailID); err != nil {
			return err
		}
		after := before
		after.ThumbnailID = &logo.id
		return clubs.Record(ctx, tx, caller.ID, audit.Updated, &before, after)
	})
	if err != nil {
		return err
	}
	link, err := e.Files.ReadURL(ctx, logo.key)
	if err != nil {
		return err
	}
	return web.JSON(w, struct {
		Message      string `json:"message"`
		ClubID       int    `json:"clubId"`
		ThumbnailURL string `json:"thumbnailUrl"`
	}{"Logo saved", club, link})
}
