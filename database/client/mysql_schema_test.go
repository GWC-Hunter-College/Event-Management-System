package client

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// schemaDump returns the CREATE statement of every table and view, and the topics.
func (db *testDB) schemaDump() map[string]string {
	db.Helper()
	dump := map[string]string{}
	for _, name := range db.rawIDs("SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE()") {
		row := map[string]any{}
		if err := db.client.conn.QueryRowx("SHOW CREATE TABLE `" + name + "`").MapScan(row); err != nil {
			db.Fatal(err)
		}
		for _, column := range []string{"Create Table", "Create View"} {
			if statement, ok := row[column].([]byte); ok {
				dump[name] = string(statement)
			}
		}
	}
	dump["topics rows"] = show(db.rawIDs("SELECT tag FROM topics ORDER BY tag"))
	return dump
}

func TestSchemaUpDownUp(t *testing.T) {
	t.Parallel()
	db := newEmptyDB(t, loadTime)
	db.migrateUp()
	first := db.schemaDump()
	// 19 tables, 3 views and the topic rows.
	equal(t, "objects created", len(first), 23)
	for name, statement := range first {
		if statement == "" {
			t.Errorf("no definition for %s", name)
		}
	}

	// The down file has to work on a database in use, not only on an empty one.
	db.seed()
	db.migrateDown()
	for _, kind := range []string{"tables", "views", "routines", "triggers", "events", "table_constraints"} {
		column := map[string]string{"routines": "routine_schema", "triggers": "trigger_schema", "events": "event_schema", "table_constraints": "constraint_schema"}[kind]
		if column == "" {
			column = "table_schema"
		}
		equal(t, kind+" left by the down file", db.count("information_schema."+kind+" WHERE "+column+" = DATABASE()"), 0)
	}

	db.migrateUp()
	equal(t, "schema after up, down, up", db.schemaDump(), first)
	db.seed()
}

func TestTopics(t *testing.T) {
	t.Parallel()
	db := newEmptyDB(t, loadTime)
	db.migrateUp()
	equal(t, "topics", db.rawIDs("SELECT tag FROM topics ORDER BY tag"),
		[]string{"arts", "career", "community", "sports", "technology", "women in stem"})
}

func TestConstraintsRejectBadData(t *testing.T) {
	t.Parallel()
	seeded := newDB(t)
	const (
		event        = "INSERT INTO events (title, status, start_date, end_date) VALUES ('x', ?, ?, ?)"
		announcement = "INSERT INTO announcements (title, status, posted_at) VALUES ('x', ?, ?)"
		image        = "INSERT INTO images (id, purpose, object_key, mimetype) VALUES ('new', 'event-image', ?, 'image/png')"
		notification = "INSERT INTO notifications (fk_recipient_id, type, fk_club_id, fk_actor_id, fk_announcement_id) VALUES (?, 'x', ?, ?, ?)"
	)
	start := day(1, 12, 0)
	for _, test := range []struct {
		name      string
		number    uint16
		detail    string
		statement string
		args      []any
	}{
		// Club 2 already has three topics. The fourth is new to it, so only the limit refuses it.
		{"a fourth club topic", errCheck, "chk_club_tags_slot", "INSERT INTO club_tags VALUES (2, 4, 'arts')", nil},
		{"a topic in slot 0", errCheck, "chk_club_tags_slot", "INSERT INTO club_tags VALUES (9, 0, 'arts')", nil},
		{"two topics in one slot", errDuplicate, "club_tags.PRIMARY", "INSERT INTO club_tags VALUES (9, 1, 'arts')", nil},
		{"an unknown topic", errNoParent, "fk_club_tags_topic", "INSERT INTO club_tags VALUES (9, 2, 'cooking')", nil},
		{"a topic in the wrong case", errNoParent, "fk_club_tags_topic", "INSERT INTO club_tags VALUES (9, 2, 'Arts')", nil},
		{"the same topic twice", errDuplicate, "uq_club_tags_club_tag", "INSERT INTO club_tags VALUES (9, 2, 'sports')", nil},
		{"a club name in another case", errDuplicate, "uq_clubs_name", "INSERT INTO clubs (name) VALUES ('MATH club')", nil},
		{"an event ending before it starts", errCheck, "chk_events_end_after_start", event, []any{"draft", start, start.Add(-time.Second)}},
		{"an archived event", errEnum, "status", event, []any{"archived", start, start}},
		{"a drafted event", errEnum, "status", event, []any{"drafted", start, start}},
		// Event 1 is owned by club 2.
		{"a second owner club on an event", errDuplicate, "uq_events_to_clubs_one_owner", "INSERT INTO events_to_clubs VALUES (1, 3, TRUE)", nil},
		{"the same club twice on an event", errDuplicate, "events_to_clubs.PRIMARY", "INSERT INTO events_to_clubs VALUES (1, 2, FALSE)", nil},
		{"a second owner club on an announcement", errDuplicate, "uq_announcements_to_clubs_one_owner", "INSERT INTO announcements_to_clubs VALUES (2, 3, TRUE)", nil},
		{"a posted announcement without posted_at", errCheck, "chk_announcements_posted_at", announcement, []any{"posted", nil}},
		{"a draft announcement with posted_at", errCheck, "chk_announcements_posted_at", announcement, []any{"draft", start}},
		{"a cancelled announcement", errEnum, "status", announcement, []any{"cancelled", nil}},
		{"an unknown role", errEnum, "role", "INSERT INTO club_members VALUES (?, 9, 'president')", []any{kelly}},
		{"two roles in one club", errDuplicate, "club_members.PRIMARY", "INSERT INTO club_members VALUES (?, 2, 'member')", []any{kelly}},
		{"a second file with the same object key", errDuplicate, "uq_images_object_key", image, []any{objectKeys[gwcLogo]}},
		{"a file with no object key", errNull, "object_key", image, []any{nil}},
		{"deleting a file a club uses", errReferenced, "fk_clubs_logo", "DELETE FROM images WHERE id = ?", []any{gwcLogo}},
		{"deleting a file an event uses", errReferenced, "fk_events_thumbnail", "DELETE FROM images WHERE id = ?", []any{hackathonFlyer}},
		{"deleting a file a gallery uses", errReferenced, "fk_event_images_image", "DELETE FROM images WHERE id = ?", []any{groupPhoto}},
		{"a notification for nobody", errNull, "fk_recipient_id", notification, []any{nil, gwc, kelly, welcome}},
		{"a notification for someone unknown", errNoParent, "fk_notifications_recipient", notification, []any{nobody, gwc, kelly, welcome}},
		{"a notification from an unknown club", errNoParent, "fk_notifications_club", notification, []any{li, noClub, kelly, welcome}},
		{"a notification that nobody known caused", errNoParent, "fk_notifications_actor", notification, []any{li, gwc, nobody, welcome}},
		{"a notification about an unknown announcement", errNoParent, "fk_notifications_announcement", notification, []any{li, gwc, kelly, noAnnouncement}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := seeded.client.conn.Exec(test.statement, test.args...)
			wantMySQLError(t, err, test.number, test.detail)
			// The API tells constraints apart by name, whatever the error is wrapped in.
			if err := fmt.Errorf("saving: %w", err); !Violates(err, test.detail) || Violates(err, "uq_clubs_nickname") {
				t.Errorf("Violates doesn't find %s in %v", test.detail, err)
			}
		})
	}

	if Violates(nil, "uq_clubs_name") || Violates(errors.New("uq_clubs_name"), "uq_clubs_name") {
		t.Error("Violates finds a constraint where MySQL refused nothing")
	}

	// The edges of the same rules, which are allowed.
	seeded.raw(event, "draft", start, start)
	seeded.raw(announcement, "draft", nil)
	seeded.raw(announcement, "posted", start)
	seeded.raw("INSERT INTO events_to_clubs VALUES (1, 3, FALSE)")
}

// What becomes of a notification when something it points at is deleted for good.
func TestDeletingWhatANotificationPointsAt(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	const (
		leaver = "13131313-1313-1313-1313-131313131313" // in no club, so the row can be deleted
		chess  = 10
	)
	db.raw("INSERT INTO students (id) VALUES (?)", leaver)
	db.raw("INSERT INTO clubs (id, name) VALUES (?, 'Chess Club')", chess)
	db.raw("INSERT INTO notifications (id, fk_recipient_id, type, fk_club_id, fk_actor_id, fk_announcement_id) VALUES (20, ?, 'x', ?, ?, ?), (21, ?, 'x', ?, ?, ?)",
		leaver, gwc, kelly, welcome, li, chess, leaver, welcome)

	db.raw("DELETE FROM students WHERE id = ?", leaver)
	equal(t, "the notification for them", db.count("notifications WHERE id = 20"), 0)
	equal(t, "the notification they caused", db.count("notifications WHERE id = 21 AND fk_actor_id IS NULL"), 1)

	_, err := db.client.conn.Exec("DELETE FROM clubs WHERE id = ?", chess)
	wantMySQLError(t, err, errReferenced, "fk_notifications_club")

	db.raw("DELETE FROM announcements WHERE id = ?", welcome)
	equal(t, "notifications left", db.rawIDs("SELECT id FROM notifications ORDER BY id"), []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"})
}
