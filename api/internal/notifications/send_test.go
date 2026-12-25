package notifications_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/notifications"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

// post creates a posted announcement by David for Hunter CS and tells the members of some
// clubs, as the endpoint for it will. after runs last, in the same transaction.
func post(api *apitest.API, title string, tell []int, after func() error) (id int64, err error) {
	ctx := context.Background()
	err = api.DB.WithTx(ctx, func(tx *client.Tx) error {
		created, err := tx.Exec(ctx, client.NewQuery("announcements/create/INSERT_announcement.sql", apitest.David, title, "Snacks provided.", "posted"))
		if err != nil {
			return err
		}
		if id, err = created.LastInsertId(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, client.NewQuery("announcements/create/INSERT_announcement_club_link.sql", id, apitest.HunterCS, true)); err != nil {
			return err
		}
		if err := notifications.Send(ctx, tx, notifications.AnnouncementPosted{
			AnnouncementID: int(id), ClubID: apitest.HunterCS, ActorID: apitest.David, ClubIDs: tell,
		}); err != nil {
			return err
		}
		return after()
	})
	return id, err
}

func done() error { return nil }

func total(api *apitest.API, table string) (rows int) {
	api.Helper()
	if err := api.SQL.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&rows); err != nil {
		api.Fatal(err)
	}
	return rows
}

func TestSend(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	id, err := post(api, "Study night", []int{apitest.HunterCS, apitest.GWC}, done)
	if err != nil {
		t.Fatal(err)
	}
	for student, unread := range map[string]int{
		// One more than in the seed. Li is in both clubs, and hears once.
		apitest.Kelly: 1, apitest.Kyle: 2, apitest.Anthony: 3, apitest.Shohruz: 1, apitest.Li: 3,
		// The same as in the seed. David posted it, and Maria is in neither club.
		apitest.David: 1, apitest.Maria: 0,
	} {
		wantUnread(api, student, unread)
	}
	var list struct {
		Notifications []struct {
			Type, Text, CreatedAt string
			ReadAt                *string
			Club, Link            struct {
				ID   int64
				Kind string
			}
		}
	}
	api.Get(apitest.Li, "/me/notifications?limit=1").Read(&list)
	got := list.Notifications[0]
	if got.Type != "announcement.posted" || got.Text != "Hunter CS Club posted: Study night" || got.CreatedAt != "2026-10-15T15:30:00Z" ||
		got.ReadAt != nil || got.Club.ID != apitest.HunterCS || got.Link.Kind != "announcement" || got.Link.ID != id {
		t.Errorf("Li's newest notification = %+v", got)
	}

	told := total(api, "notifications")
	for _, nobody := range [][]int{nil, {}, {999}} {
		if _, err := post(api, "Nobody hears", nobody, done); err != nil {
			t.Errorf("telling the members of clubs %v: %v", nobody, err)
		}
	}
	if now := total(api, "notifications"); now != told {
		t.Errorf("%d notifications, want still %d", now, told)
	}
}

// The change and its notifications are saved together, or neither is.
func TestSendSharesTheTransaction(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	announcements, told := total(api, "announcements"), total(api, "notifications")
	unchanged := func(when string) {
		t.Helper()
		if now := total(api, "announcements"); now != announcements {
			t.Errorf("%s: %d announcements, want still %d", when, now, announcements)
		}
		if now := total(api, "notifications"); now != told {
			t.Errorf("%s: %d notifications, want still %d", when, now, told)
		}
	}

	failure := errors.New("the next step failed")
	if _, err := post(api, "Study night", []int{apitest.HunterCS}, func() error { return failure }); !errors.Is(err, failure) {
		t.Errorf("err = %v, want %v", err, failure)
	}
	unchanged("when a later step fails")

	ctx := context.Background()
	err := api.DB.WithTx(ctx, func(tx *client.Tx) error {
		if _, err := tx.Exec(ctx, client.NewQuery("announcements/create/INSERT_announcement.sql", apitest.David, "Study night", nil, "draft")); err != nil {
			return err
		}
		return notifications.Send(ctx, tx, notifications.AnnouncementPosted{
			AnnouncementID: 999, ClubID: apitest.HunterCS, ActorID: apitest.David, ClubIDs: []int{apitest.HunterCS},
		})
	})
	if !client.Violates(err, "fk_notifications_announcement") {
		t.Errorf("about an announcement that isn't there: err = %v", err)
	}
	unchanged("when the notifications can't be saved")
}

// Two clubs hear about a lot at once, while students join and leave them and read what they
// have.
func TestSendWhileTheClubsChange(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	student := func(i int) string { return fmt.Sprintf("abababab-0000-0000-0000-%012d", i) }
	const requests = 60
	for i := range requests {
		if i%6 == 3 { // the ones who leave
			api.Send(student(i), "POST", "/clubs/2/members/me", "").Want(200, `{"message": "Successfully joined club", "clubId": 2, "joined": true}`)
		}
	}
	clubs := [][]int{{apitest.GWC, apitest.HunterCS}, {apitest.HunterCS, apitest.GWC}}
	got := apitest.AtOnce(requests, func(i int) apitest.Response {
		switch i % 6 {
		case 0, 1:
			if _, err := post(api, "Study night", clubs[i%2], done); err != nil {
				t.Errorf("posting: %v", err)
				return apitest.Response{Status: 500}
			}
			return apitest.Response{Status: 200}
		case 2:
			return api.Send(student(i), "POST", "/clubs/3/members/me", "")
		case 3:
			return api.Send(student(i), "DELETE", "/clubs/2/members/me", "")
		case 4:
			return api.Send(apitest.Li, "POST", "/me/notifications/read-all", "")
		default:
			return api.Send(apitest.Li, "PATCH", "/me/notifications/13", fmt.Sprintf(`{"read": %t}`, i%4 == 1))
		}
	})
	if !reflect.DeepEqual(got, map[int]int{200: requests}) {
		t.Errorf("statuses = %v, want %d times 200", got, requests)
	}
	// Those who were in one of the clubs all along heard about all 20.
	wantUnread(api, apitest.Kelly, 20)
	wantUnread(api, apitest.Shohruz, 20)
}
