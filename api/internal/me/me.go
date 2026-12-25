// Package me serves the endpoints about the signed-in student. The contracts are in
// api/endpoints/me.md.
package me

import (
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/events"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/storage"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Endpoints is what the /me endpoints need. Each one is given the caller, and reads
// nothing about anyone else.
type Endpoints struct {
	DB    *client.Client
	Files storage.Files
}

// Get is GET /me.
func (e Endpoints) Get(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	var student struct {
		ID      string  `json:"id" db:"id"`
		Email   *string `json:"email" db:"email"` // null until a token has brought one
		IsAdmin bool    `json:"isAdmin"`
	}
	if err := e.DB.Get(r.Context(), &student, client.NewQuery("me/get/SELECT_student_by_sub.sql", caller.ID)); err != nil {
		return err // the gate has just made sure that the row exists
	}
	if err := e.DB.Get(r.Context(), &student.IsAdmin, client.NewQuery("authorization/admins/is_admin/IS_admin.sql", caller.ID)); err != nil {
		return err
	}
	return web.JSON(w, struct {
		Message string `json:"message"`
		Student any    `json:"student"`
	}{fetched(caller), student})
}

// fetched is the message of both GET /me and GET /me/clubs, as the contracts have it.
func fetched(caller auth.Caller) string { return "Successfully fetched student " + caller.ID }

// Club is a club the caller belongs to.
type Club struct {
	ID           int     `json:"id" db:"id"`
	Name         string  `json:"name" db:"name"`
	ThumbnailURL *string `json:"thumbnailUrl,omitempty" db:"thumbnail_url"` // the logo
	Verified     bool    `json:"verified" db:"verified"`
	Role         string  `json:"role" db:"role"` // member, eboard or owner
}

// Clubs is GET /me/clubs. It has the caller's unverified clubs too.
func (e Endpoints) Clubs(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	clubs := []Club{} // so that no clubs is [], not null
	if err := e.DB.Select(r.Context(), &clubs, client.NewQuery("me/clubs/list/SELECT_student_clubs.sql", caller.ID)); err != nil {
		return err
	}
	for i := range clubs {
		var err error
		if clubs[i].ThumbnailURL, err = storage.ReadURL(r.Context(), e.Files, clubs[i].ThumbnailURL); err != nil {
			return err
		}
	}
	return web.JSON(w, struct {
		Message string `json:"message"`
		Clubs   []Club `json:"clubs"`
	}{fetched(caller), clubs})
}

// Events is GET /me/events: the public events of every club the caller belongs to,
// verified or not. It takes the same parameters as the other event lists.
func (e Endpoints) Events(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	return events.Endpoints{DB: e.DB, Files: e.Files}.WriteList(w, r, "me/events/list/SELECT_student_events.sql", caller.ID)
}
