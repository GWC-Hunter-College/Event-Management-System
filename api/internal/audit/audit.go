// Package audit records the edit history: who changed a club or an event, and what it
// said before. The rules are under "Edit history" in database/README.md.
package audit

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"reflect"
	"slices"

	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// What an entry is about, and what happened to it.
const (
	Club  = "club"
	Event = "event"

	Created   = "created"
	Updated   = "updated"
	Posted    = "posted" // also when a cancelled event is posted again
	Cancelled = "cancelled"
)

// Entry is one change to a club or an event.
type Entry struct {
	EntityType string // Club or Event
	EntityID   int
	Label      string // its name or title after the change
	Action     string
	ActorID    string
	ClubIDs    []int // the clubs it belonged to, before or after: their e-boards may read this

	// The club or event before and after, as structs whose JSON names are the API's own.
	// Old is nil when it was created.
	Old, New any
}

// Record adds an entry to the history. Call it as the last step of the transaction that
// makes the change, so that both are saved or neither is. It keeps only the fields that
// changed. An update that changed nothing isn't recorded.
func Record(ctx context.Context, tx *client.Tx, entry Entry) error {
	was, is, err := changes(entry.Old, entry.New)
	if err != nil {
		return err
	}
	if entry.Action == Updated && len(is) == 0 {
		return nil
	}
	clubs := append([]int{}, entry.ClubIDs...)
	slices.Sort(clubs)
	readers, err := json.Marshal(slices.Compact(clubs))
	if err != nil {
		return err
	}
	var role *string // stays nil for someone who's on none of the clubs' e-boards
	err = tx.Get(ctx, &role, client.NewQuery("audit/create/SELECT_actor_role.sql", entry.ActorID, string(readers)))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err = tx.Exec(ctx, client.NewQuery("audit/create/INSERT_audit_entry.sql",
		entry.EntityType, entry.EntityID, entry.Label, entry.Action, entry.ActorID, role, string(readers), was, is))
	return err
}

// values are some fields of a club or an event, by name.
type values map[string]any

// Value makes them a JSON object in the database, or NULL when there are none.
func (v values) Value() (driver.Value, error) {
	if len(v) == 0 {
		return nil, nil
	}
	text, err := json.Marshal(v)
	return string(text), err
}

func fields(version any) (values, error) {
	text, err := json.Marshal(version)
	if err != nil {
		return nil, err
	}
	var all values
	err = json.Unmarshal(text, &all)
	return all, err
}

// changes returns the fields that differ between two versions, as they were and as they
// are now. A field that's null is the same as one that's missing.
func changes(before, after any) (was, is values, err error) {
	if was, err = fields(before); err != nil {
		return nil, nil, err
	}
	if is, err = fields(after); err != nil {
		return nil, nil, err
	}
	for name := range is {
		if reflect.DeepEqual(was[name], is[name]) {
			delete(was, name)
			delete(is, name)
		}
	}
	return was, is, nil
}
