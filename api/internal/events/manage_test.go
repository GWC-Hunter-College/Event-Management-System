package events_test

import (
	"context"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/events"
)

func TestRequireManager(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	// The hackathon's author has left Hunter CS's e-board.
	api.Run("UPDATE club_members SET role = 'member' WHERE fk_student_id = ? AND fk_club_id = ?", apitest.Shohruz, apitest.HunterCS)

	const refused = "403: Only the e-board and owners of the event's clubs can do this"
	for _, test := range []struct {
		who, student string
		event        int
		want         string // "" when they're let through
	}{
		{"an owner of the club", apitest.David, apitest.Hackathon, ""},
		{"an owner of a co-host", apitest.Aaron, apitest.Hackathon, ""},
		{"an e-board member, on a draft", apitest.Anthony, apitest.Speakers, ""},
		{"an e-board member of an unverified club", apitest.James, apitest.Festival, ""},
		{"a member, who's also the author", apitest.Shohruz, apitest.Hackathon, refused},
		{"an owner of another club", apitest.Kelly, apitest.Hackathon, refused},
		{"an admin", apitest.Fatima, apitest.Speakers, refused},
		{"an unknown event", apitest.Kelly, 999, "404: No events found with eventId 999"},
		{"the owner, once it's deleted", apitest.Ryan, apitest.MusicNight, "404: No events found with eventId 9"},
	} {
		apitest.WantRefusal(t, test.who, events.RequireManager(context.Background(), api.DB, test.student, test.event), test.want)
	}
}
