package notifications

import (
	"context"
	"encoding/json"

	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// Message is something that people are told: one of the types below.
type Message interface{ details() details }

// details is what every message comes down to. Each person who's told gets a row with it.
type details struct {
	kind         string // one of the types in types.go
	club         int    // who it's from
	actor        string // who caused it, and isn't told
	announcement int    // what it's about
	tell         []int  // the clubs whose members are told
}

// Send tells people about a change. Call it in the transaction that makes the change, after
// its writes and before the history entry. So nobody hears about a change that was undone,
// and none is saved without them hearing about it.
func Send(ctx context.Context, tx *client.Tx, message Message) error {
	d := message.details()
	clubs, err := json.Marshal(d.tell)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, client.NewQuery("notifications/create/INSERT_notifications.sql",
		d.kind, d.club, d.actor, d.announcement, string(clubs), d.actor))
	return err
}

// AnnouncementPosted tells the members of some clubs that an announcement is out.
type AnnouncementPosted struct {
	AnnouncementID int
	ClubID         int    // the club that posted it
	ActorID        string // who posted it
	ClubIDs        []int  // the clubs whose members are told. Someone in two hears once.
}

func (m AnnouncementPosted) details() details {
	return details{kind: announcementPosted, club: m.ClubID, actor: m.ActorID, announcement: m.AnnouncementID, tell: m.ClubIDs}
}
