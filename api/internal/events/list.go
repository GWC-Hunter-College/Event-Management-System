package events

import (
	"fmt"
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/clubs"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// List is GET /events.
func (e Endpoints) List(w http.ResponseWriter, r *http.Request) error {
	verifiedOnly, err := clubs.VerifiedOnly(r)
	if err != nil {
		return err
	}
	return e.WriteList(w, r, "events/read/SELECT_events.sql", verifiedOnly)
}

// ListForClub is GET /clubs/{clubId}/events. The club may be unverified.
func (e Endpoints) ListForClub(w http.ResponseWriter, r *http.Request) error {
	club, err := web.ID(r, "clubId")
	if err != nil {
		return err
	}
	if err := clubs.RequireExists(r.Context(), e.DB, club); err != nil {
		return err
	}
	return e.WriteList(w, r, "clubs/events/list/SELECT_club_events.sql", club)
}

// Drafts is GET /clubs/{clubId}/events/drafts, for the club's e-board and owners. The
// drafts it co-hosts are in it too.
func (e Endpoints) Drafts(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	club, err := web.ID(r, "clubId")
	if err != nil {
		return err
	}
	if err := clubs.RequireManager(r.Context(), e.DB, caller.ID, club); err != nil {
		return err
	}
	query, err := web.Query(r)
	if err != nil {
		return err
	}
	limit, offset, err := paging(query)
	if err != nil {
		return err
	}
	return e.writeEvents(w, r, client.NewQuery("clubs/events/drafts/SELECT_club_drafts.sql", club, limit, offset))
}

// WriteList answers with the events that a list query finds. The query takes the first
// argument, then the request's list parameters.
func (e Endpoints) WriteList(w http.ResponseWriter, r *http.Request, path string, first any) error {
	args, err := listArgs(r)
	if err != nil {
		return err
	}
	return e.writeEvents(w, r, client.NewQuery(path, append([]any{first}, args...)...))
}

func (e Endpoints) writeEvents(w http.ResponseWriter, r *http.Request, query client.Query) error {
	var rows []row
	if err := e.DB.Select(r.Context(), &rows, query); err != nil {
		return err
	}
	events := []Event{} // so that no events is [], not null
	for _, row := range rows {
		event, err := row.event(r.Context(), e.Files)
		if err != nil {
			return err
		}
		events = append(events, event)
	}
	return web.JSON(w, struct {
		Message string  `json:"message"`
		Events  []Event `json:"events"`
	}{fmt.Sprintf("Successfully fetched %d events", len(events)), events})
}
