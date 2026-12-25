package audit_test

import (
	"context"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// version is a thing that changes. Real ones are in the events and clubs packages.
type version struct {
	Title    string  `json:"title"`
	Location *string `json:"location"`
	Clubs    []int   `json:"associates"`
}

func TestRecord(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	room := "Room 1"
	record := func(entry audit.Entry) {
		t.Helper()
		entry.EntityType, entry.EntityID, entry.Label = audit.Event, apitest.Speakers, "Speakers"
		if err := api.DB.WithTx(context.Background(), func(tx *client.Tx) error {
			return audit.Record(context.Background(), tx, entry)
		}); err != nil {
			t.Fatal(err)
		}
	}

	// A new event: every field it has, and nothing under old.
	record(audit.Entry{
		Action: audit.Created, ActorID: apitest.Kyle, ClubIDs: []int{apitest.HunterCS, apitest.GWC, apitest.HunterCS},
		New: version{"Speakers", nil, []int{3}},
	})
	// Only the fields that changed, including one that was empty.
	record(audit.Entry{
		Action: audit.Updated, ActorID: apitest.Kelly, ClubIDs: []int{apitest.GWC},
		Old: version{"Speakers", nil, []int{3}}, New: version{"Speakers", &room, []int{}},
	})
	// Saving without changing anything isn't a change.
	record(audit.Entry{
		Action: audit.Updated, ActorID: apitest.Kelly, ClubIDs: []int{apitest.GWC},
		Old: version{"Speakers", &room, []int{}}, New: version{"Speakers", &room, []int{}},
	})
	// Li is only a member of GWC, and Fatima is only an admin. Neither has a role to record.
	for _, student := range []string{apitest.Li, apitest.Fatima} {
		record(audit.Entry{
			Action: audit.Cancelled, ActorID: student, ClubIDs: []int{apitest.GWC},
			Old: version{Title: "Speakers", Location: &room}, New: version{Title: "Talks"},
		})
	}

	api.WantHistory(audit.Event, apitest.Speakers,
		`{"action": "created", "label": "Speakers", "actor": "`+apitest.Kyle+`", "role": "eboard", "clubs": [2, 3], "old": null, "new": {"title": "Speakers", "associates": [3]}}`,
		`{"action": "updated", "label": "Speakers", "actor": "`+apitest.Kelly+`", "role": "owner", "clubs": [2], "old": {"location": null, "associates": [3]}, "new": {"location": "Room 1", "associates": []}}`,
		`{"action": "cancelled", "label": "Speakers", "actor": "`+apitest.Li+`", "role": null, "clubs": [2], "old": {"title": "Speakers", "location": "Room 1"}, "new": {"title": "Talks", "location": null}}`,
		`{"action": "cancelled", "label": "Speakers", "actor": "`+apitest.Fatima+`", "role": null, "clubs": [2], "old": {"title": "Speakers", "location": "Room 1"}, "new": {"title": "Talks", "location": null}}`,
	)
}

// If the history can't be written, the change it describes isn't saved either.
func TestRecordFailureUndoesTheChange(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	ctx := context.Background()
	err := api.DB.WithTx(ctx, func(tx *client.Tx) error {
		if _, err := tx.Exec(ctx, client.NewQuery("clubs/update/UPDATE_club.sql", "Renamed", apitest.GWC)); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			EntityType: audit.Club, EntityID: apitest.GWC, Label: "Renamed", Action: audit.Updated,
			ActorID: apitest.Newcomer, // has no students row
			Old:     version{Title: "Girls Who Code @ Hunter"}, New: version{Title: "Renamed"},
		})
	})
	if err == nil {
		t.Error("an entry by an unknown student was accepted")
	}
	var name string
	if err := api.SQL.QueryRow("SELECT name FROM clubs WHERE id = ?", apitest.GWC).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Girls Who Code @ Hunter" {
		t.Errorf("the club is now %q", name)
	}
}
