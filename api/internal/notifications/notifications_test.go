package notifications_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
)

// The seed's notifications are listed in its comments. Li has 13, 8, 4 (read), and 2, which
// is about an announcement that was deleted. Kyle has 10 and 5 (read).

func wantUnread(api *apitest.API, student string, want int) {
	api.Helper()
	api.Get(student, "/me/notifications/unread-count").
		Want(200, fmt.Sprintf(`{"message": "Successfully counted unread notifications", "unreadCount": %d}`, want))
}

func wantIDs(api *apitest.API, student, query string, want ...int) {
	api.Helper()
	response := api.Get(student, "/me/notifications"+query)
	if got := response.IDs("notifications"); !reflect.DeepEqual(got, append([]int{}, want...)) {
		api.Errorf("%s: ids = %v, want %v", response.Request, got, want)
	}
}

func TestList(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	api.Get(apitest.Li, "/me/notifications").Want(200, `{
		"message": "Successfully fetched 3 notifications",
		"unreadCount": 2,
		"notifications": [
			{
				"id": 13, "type": "announcement.posted", "createdAt": "2026-10-15T03:30:00Z", "readAt": null,
				"club": {"id": 2, "name": "Girls Who Code @ Hunter", "thumbnailUrl": "https://images.test/clubs/2/thumbnails/a0000000-0000-0000-0000-000000000001.png"},
				"text": "Girls Who Code @ Hunter posted: Welcome back!",
				"link": {"kind": "announcement", "id": 5}
			},
			{
				"id": 8, "type": "announcement.posted", "createdAt": "2026-10-14T15:30:00Z", "readAt": null,
				"club": {"id": 2, "name": "Girls Who Code @ Hunter", "thumbnailUrl": "https://images.test/clubs/2/thumbnails/a0000000-0000-0000-0000-000000000001.png"},
				"text": "Girls Who Code @ Hunter posted: Meeting moved to Room 715",
				"link": {"kind": "announcement", "id": 2}
			},
			{
				"id": 4, "type": "announcement.posted", "createdAt": "2026-10-13T15:30:00Z", "readAt": "2026-10-14T15:30:00Z",
				"club": {"id": 3, "name": "Hunter CS Club", "thumbnailUrl": "https://images.test/clubs/3/thumbnails/a0000000-0000-0000-0000-000000000002.png"},
				"text": "Hunter CS Club posted: HunterHacks registration is open",
				"link": {"kind": "announcement", "id": 1}
			}
		]
	}`)

	none := `{"message": "Successfully fetched 0 notifications", "unreadCount": 0, "notifications": []}`
	api.Get(apitest.Newcomer, "/me/notifications").Want(200, none)
	api.Get("", "/me/notifications").WantError(401, "Missing or invalid token")

	// A deleted announcement takes its notifications along, and brings them back.
	api.Get(apitest.Shohruz, "/me/notifications").Want(200, none)
	wantUnread(api, apitest.Shohruz, 0)
	api.Run("UPDATE announcements SET deleted_at = NULL WHERE id = 4")
	wantIDs(api, apitest.Shohruz, "", 1)
	wantUnread(api, apitest.Shohruz, 1)

	// A club with no logo has no link to one, and a new title and name show at once.
	api.Run("UPDATE announcements SET title = 'Hello' WHERE id = 5")
	api.Run("UPDATE clubs SET name = 'GWC', fk_logo_id = NULL WHERE id = 2")
	api.Get(apitest.Kyle, "/me/notifications?limit=1").Want(200, `{
		"message": "Successfully fetched 1 notifications",
		"unreadCount": 1,
		"notifications": [{
			"id": 10, "type": "announcement.posted", "createdAt": "2026-10-15T03:30:00Z", "readAt": null,
			"club": {"id": 2, "name": "GWC"}, "text": "GWC posted: Hello", "link": {"kind": "announcement", "id": 5}
		}]
	}`)

	// This version doesn't know what to say about 8. The others still show, and so does 2,
	// whose announcement was restored above.
	api.Run("UPDATE notifications SET type = 'announcement.pinned' WHERE id = 8")
	wantIDs(api, apitest.Li, "", 13, 4, 2)
}

func TestListParameters(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	wantIDs(api, apitest.Li, "?limit=2", 13, 8)
	wantIDs(api, apitest.Li, "?limit=2&before=8", 4)
	wantIDs(api, apitest.Li, "?before=13", 8, 4)
	wantIDs(api, apitest.Li, "?before=4")
	wantIDs(api, apitest.Li, "?unread=true", 13, 8)
	wantIDs(api, apitest.Li, "?unread=true&before=13", 8)
	wantIDs(api, apitest.Li, "?unread=false", 13, 8, 4)
	wantIDs(api, apitest.Li, "?before=9223372036854775807&limit=50", 13, 8, 4)

	// 20 of them, unless the request says otherwise.
	api.Run(`INSERT INTO notifications (fk_recipient_id, type, fk_club_id, fk_announcement_id)
		WITH RECURSIVE n AS (SELECT 1 i UNION ALL SELECT i + 1 FROM n WHERE i < 60)
		SELECT ?, 'announcement.posted', 2, 2 FROM n`, apitest.Kelly)
	for query, want := range map[string]int{"": 20, "?limit=50": 50} {
		response := api.Get(apitest.Kelly, "/me/notifications"+query)
		if got := len(response.IDs("notifications")); got != want {
			t.Errorf("%s: %d notifications, want %d", response.Request, got, want)
		}
	}
	wantUnread(api, apitest.Kelly, 60)

	for _, query := range []string{"0", "51", "-1", "ten", "2.5", ""} {
		api.Get(apitest.Li, "/me/notifications?limit="+query).WantError(400, "Invalid limit. Must be between 1 and 50.")
	}
	for _, query := range []string{"0", "-1", "last", "9223372036854775808", ""} {
		api.Get(apitest.Li, "/me/notifications?before="+query).WantError(400, "Invalid before. Must be a notification's id.")
	}
	for _, query := range []string{"yes", "1", "TRUE", ""} {
		api.Get(apitest.Li, "/me/notifications?unread="+query).WantError(400, "Invalid unread. Use true or false.")
	}
	api.Get(apitest.Li, "/me/notifications?limit=%zz").WantError(400, "The query string is malformed")
}

func TestUnreadCount(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	for student, want := range map[string]int{apitest.Li: 2, apitest.Kyle: 1, apitest.David: 1, apitest.Kelly: 0, apitest.Newcomer: 0} {
		wantUnread(api, student, want)
	}
	api.Get("", "/me/notifications/unread-count").WantError(401, "Missing or invalid token")
}

func TestMark(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	mark := func(student string, id any, body string) apitest.Response {
		return api.Send(student, "PATCH", fmt.Sprintf("/me/notifications/%v", id), body)
	}
	updated := func(id int64, unread int) string {
		return fmt.Sprintf(`{"message": "Successfully updated notification %d", "unreadCount": %d}`, id, unread)
	}

	mark(apitest.Li, 13, `{"read": true}`).Want(200, updated(13, 1))
	mark(apitest.Li, 13, `{"read": true}`).Want(200, updated(13, 1)) // a second click
	wantIDs(api, apitest.Li, "?unread=true", 8)
	mark(apitest.Li, 13, `{"read": false}`).Want(200, updated(13, 2))
	wantIDs(api, apitest.Li, "?unread=true", 13, 8)

	// One that was read keeps the time it was first read.
	mark(apitest.Li, 4, `{"read": true}`).Want(200, updated(4, 2))
	var read string
	if err := api.SQL.QueryRow("SELECT DATE_FORMAT(read_at, '%Y-%m-%d %H:%i') FROM notifications WHERE id = 4").Scan(&read); err != nil {
		t.Fatal(err)
	}
	if read != "2026-10-14 15:30" {
		t.Errorf("notification 4 was read at %s, want 2026-10-14 15:30", read)
	}

	// A page can be older than the announcement's deletion. The count leaves this one out
	// both before and after.
	mark(apitest.Li, 2, `{"read": true}`).Want(200, updated(2, 2))

	// The ids are 64 bits.
	api.Run("INSERT INTO notifications (id, fk_recipient_id, type, fk_club_id, fk_announcement_id) VALUES (3000000000, ?, 'announcement.posted', 2, 2)", apitest.Li)
	wantUnread(api, apitest.Li, 3)
	mark(apitest.Li, 3000000000, `{"read": true}`).Want(200, updated(3000000000, 2))

	// Someone else's looks the same as one that isn't there.
	mark(apitest.Li, 10, `{"read": true}`).WantError(404, "Notification with id 10 not found")
	mark(apitest.Li, 999, `{"read": true}`).WantError(404, "Notification with id 999 not found")
	wantUnread(api, apitest.Kyle, 1)

	mark("", 13, `{"read": true}`).WantError(401, "Missing or invalid token")
	mark(apitest.Li, "last", `{"read": true}`).WantError(400, "notificationId must be a positive integer")
	mark(apitest.Li, 0, `{"read": true}`).WantError(400, "notificationId must be a positive integer")
	mark(apitest.Li, 13, "").WantError(400, "The body must be a JSON object")
	mark(apitest.Li, 13, "[]").WantError(400, "The body must be a JSON object")
	mark(apitest.Li, 13, "{}").WantInvalid("read", "is required")
	mark(apitest.Li, 13, `{"read": null}`).WantInvalid("read", "is required")
	mark(apitest.Li, 13, `{"read": "yes"}`).WantInvalid("read", "has the wrong type")
	wantIDs(api, apitest.Li, "?unread=true", 13, 8)
}

func TestMarkAll(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	markAll := func(student, body string) apitest.Response {
		return api.Send(student, "POST", "/me/notifications/read-all", body)
	}
	marked := func(n, unread int) string {
		return fmt.Sprintf(`{"message": "Marked %d notifications read", "unreadCount": %d}`, n, unread)
	}

	// The page showed 8 and older, and 13 arrived since. 2 isn't in the list, but it's
	// marked too.
	markAll(apitest.Li, `{"upTo": 8}`).Want(200, marked(2, 1))
	wantIDs(api, apitest.Li, "?unread=true", 13)
	markAll(apitest.Li, "").Want(200, marked(1, 0))
	markAll(apitest.Li, "").Want(200, marked(0, 0))
	wantIDs(api, apitest.Li, "", 13, 8, 4)

	// Nobody else's change.
	for student, unread := range map[string]int{apitest.Kyle: 1, apitest.David: 1, apitest.Anthony: 2} {
		wantUnread(api, student, unread)
	}
	markAll(apitest.Anthony, "{}").Want(200, marked(2, 0))
	markAll(apitest.Newcomer, "").Want(200, marked(0, 0))

	markAll("", "").WantError(401, "Missing or invalid token")
	for _, upTo := range []string{"0", "-1", "null"} {
		markAll(apitest.Kyle, `{"upTo": `+upTo+`}`).WantInvalid("upTo", "must be a positive integer")
	}
	for _, upTo := range []string{`"10"`, "1.5", "9223372036854775808", "[]"} {
		markAll(apitest.Kyle, `{"upTo": `+upTo+`}`).WantInvalid("upTo", "has the wrong type")
	}
	markAll(apitest.Kyle, "everything").WantError(400, "The body must be a JSON object")
	wantUnread(api, apitest.Kyle, 1)
}

// Clicking a notification and "Mark all as read" at the same moment lock the same rows in a
// different order, so MySQL undoes one of them at times.
func TestMarkManyAtOnce(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	const last = 60
	api.Run(`INSERT INTO notifications (id, fk_recipient_id, type, fk_club_id, fk_announcement_id)
		WITH RECURSIVE n AS (SELECT 21 i UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		SELECT i, ?, 'announcement.posted', 2, 2 FROM n`, last, apitest.Li)
	got := apitest.AtOnce(40, func(i int) apitest.Response {
		if i%4 == 0 {
			return api.Send(apitest.Li, "POST", "/me/notifications/read-all", "")
		}
		return api.Send(apitest.Li, "PATCH", fmt.Sprintf("/me/notifications/%d", last-i), `{"read": true}`)
	})
	if !reflect.DeepEqual(got, map[int]int{200: 40}) {
		t.Errorf("statuses = %v, want 40 times 200", got)
	}
	wantUnread(api, apitest.Li, 0)
}
