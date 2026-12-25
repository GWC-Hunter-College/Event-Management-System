// Package memberships serves joining and leaving a club. The contracts are in
// api/endpoints/memberships.md.
package memberships

import (
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/clubs"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Endpoints is what the membership endpoints need. The student is always the caller, so
// nobody can add or remove anyone else.
type Endpoints struct {
	DB *client.Client
}

// Join is POST /clubs/{clubId}/members/me. The club may be unverified.
func (e Endpoints) Join(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	club, err := web.ID(r, "clubId")
	if err != nil {
		return err
	}
	if err := clubs.RequireExists(r.Context(), e.DB, club); err != nil {
		return err
	}
	// One guarded statement, so it needs no transaction.
	added, err := e.DB.Exec(r.Context(), client.NewQuery("clubs/members/create/INSERT_club_member.sql", club, caller.ID))
	if err != nil {
		return err
	}
	if rows, err := added.RowsAffected(); err != nil {
		return err
	} else if rows == 0 {
		return web.Conflict("You're already a member of this club")
	}
	return web.JSON(w, struct {
		Message string `json:"message"`
		ClubID  int    `json:"clubId"`
		Joined  bool   `json:"joined"`
	}{"Successfully joined club", club, true})
}

// Leave is DELETE /clubs/{clubId}/members/me. A club's last owner can't leave.
func (e Endpoints) Leave(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	club, err := web.ID(r, "clubId")
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = e.DB.WithTx(ctx, func(tx *client.Tx) error {
		// Lock the club first. Otherwise its last two owners could leave at the same
		// moment, each while the other still counts.
		var owners []string
		if err := tx.Select(ctx, &owners, client.NewQuery("clubs/members/update_role/SELECT_club_owners_for_update.sql", club)); err != nil {
			return err
		}
		removed, err := tx.Exec(ctx, client.NewQuery("clubs/members/leave/DELETE_club_member.sql", caller.ID, club))
		if err != nil {
			return err
		}
		if rows, err := removed.RowsAffected(); err != nil || rows > 0 {
			return err
		}
		// Nothing was removed. Either the caller isn't in the club, or is its last owner.
		var member bool
		if err := tx.Get(ctx, &member, client.NewQuery("authorization/clubs/is_member/IS_club_member.sql", caller.ID, club)); err != nil {
			return err
		}
		if member {
			return web.Forbidden("You're the club's last owner, so you can't leave")
		}
		return web.NotFound("You aren't a member of a club with id %d", club)
	})
	if err != nil {
		return err
	}
	return web.JSON(w, struct {
		Message string `json:"message"`
		ClubID  int    `json:"clubId"`
		Left    bool   `json:"left"`
	}{"Successfully left club", club, true})
}
