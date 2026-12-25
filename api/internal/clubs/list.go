package clubs

import (
	"fmt"
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// List is GET /clubs.
func (e Endpoints) List(w http.ResponseWriter, r *http.Request) error {
	verifiedOnly, err := VerifiedOnly(r)
	if err != nil {
		return err
	}
	clubs := []Club{} // so that no clubs is [], not null
	if err := e.DB.Select(r.Context(), &clubs, client.NewQuery("clubs/list/SELECT_clubs.sql", verifiedOnly)); err != nil {
		return err
	}
	for i := range clubs {
		if err := clubs[i].signLogo(r.Context(), e.Files); err != nil {
			return err
		}
	}
	return web.JSON(w, struct {
		Message string `json:"message"`
		Clubs   []Club `json:"clubs"`
	}{fmt.Sprintf("Successfully fetched %d clubs", len(clubs)), clubs})
}
