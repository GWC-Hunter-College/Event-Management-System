package clubs

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Get is GET /clubs/{clubId}. It returns unverified clubs too.
func (e Endpoints) Get(w http.ResponseWriter, r *http.Request) error {
	id, err := web.ID(r, "clubId")
	if err != nil {
		return err
	}
	var club Detail
	err = e.DB.Get(r.Context(), &club, client.NewQuery("clubs/get/SELECT_club.sql", id))
	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(id)
	}
	if err != nil {
		return err
	}
	if err := club.signLogo(r.Context(), e.Files); err != nil {
		return err
	}
	return web.JSON(w, struct {
		Message string `json:"message"`
		Club    Detail `json:"club"`
	}{fmt.Sprintf("Successfully fetched club %d", id), club})
}
