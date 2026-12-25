package client

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

type notificationRow struct {
	ID                int        `db:"id"`
	Type              string     `db:"type"`
	CreatedAt         time.Time  `db:"created_at"`
	ReadAt            *time.Time `db:"read_at"`
	ClubID            int        `db:"club_id"`
	ClubName          string     `db:"club_name"`
	ClubLogoObjectKey *string    `db:"club_logo_object_key"`
	AnnouncementID    int        `db:"announcement_id"`
	AnnouncementTitle string     `db:"announcement_title"`
}

const allIDs = 9223372036854775807 // the highest BIGINT

func (db *testDB) notifications(student string, before int, unreadOnly bool, limit int) []notificationRow {
	db.Helper()
	var rows []notificationRow
	if err := db.choose(&rows, NewQuery("notifications/list/SELECT_my_notifications.sql", student, before, unreadOnly, limit)); err != nil {
		db.Fatal(err)
	}
	return rows
}

func (db *testDB) notificationIDs(student string, before int, unreadOnly bool, limit int) []int {
	db.Helper()
	ids := []int{}
	for _, row := range db.notifications(student, before, unreadOnly, limit) {
		ids = append(ids, row.ID)
	}
	return ids
}

// readAt returns when a notification was read, or nil.
func (db *testDB) readAt(id int) (read *time.Time) {
	db.Helper()
	db.rawGet(&read, "SELECT read_at FROM notifications WHERE id = ?", id)
	return read
}

const restoreHoursCancelled = "UPDATE announcements SET deleted_at = NULL WHERE id = 4"

// The seed's notifications: 1 (Shohruz) and 2 (Li) are about an announcement that was
// deleted, 3 (David) and 4 (Li, read) about the registration, 5 to 9 (Kyle, who has read
// it, Anthony, Sophia, Li and the student with no email) about the room change, and 10 to
// 14 (the same five) about the welcome.
var notificationQueryTests = map[string]func(*testDB){
	"notifications/list/SELECT_my_notifications.sql": func(db *testDB) {
		const path = "notifications/list/SELECT_my_notifications.sql"
		dayAgo := loadTime.Add(-1 * days)
		want := []notificationRow{
			{13, "announcement.posted", loadTime.Add(-12 * hour), nil, gwc, "Girls Who Code @ Hunter", ptr(objectKeys[gwcLogo]), welcome, "Welcome back!"},
			{8, "announcement.posted", dayAgo, nil, gwc, "Girls Who Code @ Hunter", ptr(objectKeys[gwcLogo]), roomChange, "Meeting moved to Room 715"},
			{4, "announcement.posted", loadTime.Add(-2 * days), &dayAgo, hunterCS, "Hunter CS Club", ptr(objectKeys[csLogo]), registration, "HunterHacks registration is open"},
		}
		equal(db.T, "Li's notifications", db.notifications(li, allIDs, false, 50), want)
		equal(db.T, "the newest two", db.notificationIDs(li, allIDs, false, 2), []int{13, 8})
		equal(db.T, "older than 13", db.notificationIDs(li, 13, false, 50), []int{8, 4})
		equal(db.T, "older than the oldest", db.notificationIDs(li, 4, false, 50), []int{})
		equal(db.T, "unread", db.notificationIDs(li, allIDs, true, 50), []int{13, 8})
		equal(db.T, "Kyle's", db.notificationIDs(kyle, allIDs, false, 50), []int{10, 5})
		equal(db.T, "someone's who isn't told anything", db.notificationIDs(kelly, allIDs, false, 50), []int{})

		// A deleted announcement hides its notifications, and a restored one brings them back.
		equal(db.T, "Shohruz's", db.notificationIDs(shohruz, allIDs, false, 50), []int{})
		db.raw(restoreHoursCancelled)
		equal(db.T, "Shohruz's, once it's restored", db.notificationIDs(shohruz, allIDs, false, 50), []int{1})

		// The row holds no copy of what it's about.
		db.raw("UPDATE announcements SET title = 'Meeting moved to Room 9' WHERE id = ?", roomChange)
		db.raw("UPDATE clubs SET name = 'GWC', fk_logo_id = NULL WHERE id = ?", gwc)
		want[1].ClubName, want[1].ClubLogoObjectKey, want[1].AnnouncementTitle = "GWC", nil, "Meeting moved to Room 9"
		equal(db.T, "after its club and announcement changed", db.notifications(li, 13, false, 1), want[1:2])

		// Reading anything but the caller's own part of the table gets slower as it grows.
		rows, err := db.client.conn.Queryx("EXPLAIN "+mustLoad(db.T, path), li, allIDs, false, 20)
		if err != nil {
			db.Fatal(err)
		}
		defer rows.Close()
		indexes := map[string]string{}
		for rows.Next() {
			plan := map[string]any{}
			if err := rows.MapScan(plan); err != nil {
				db.Fatal(err)
			}
			indexes[fmt.Sprintf("%s", plan["table"])] = fmt.Sprintf("%s", plan["key"])
		}
		equal(db.T, "the index it reads", indexes["n"], "idx_notifications_recipient")
	},
	"notifications/count/SELECT_my_unread_count.sql": func(db *testDB) {
		const path = "notifications/count/SELECT_my_unread_count.sql"
		for student, want := range map[string]string{li: "2", kyle: "1", david: "1", kelly: "0", nobody: "0"} {
			equal(db.T, "unread for "+student, db.value(path, student), want)
		}
		agree := func(when string) {
			db.Helper()
			for _, student := range allStudents {
				equal(db.T, when+": the count and the list for "+student, db.value(path, student), fmt.Sprint(len(db.notifications(student, allIDs, true, 50))))
			}
		}
		agree("with a deleted announcement")
		equal(db.T, "Shohruz's", db.value(path, shohruz), "0")
		db.raw(restoreHoursCancelled)
		agree("once it's restored")
		equal(db.T, "Shohruz's, once it's restored", db.value(path, shohruz), "1")
	},
	"notifications/get/EXISTS_my_notification.sql": func(db *testDB) {
		const path = "notifications/get/EXISTS_my_notification.sql"
		for _, test := range []struct {
			what    string
			id      int
			student string
			want    string
		}{
			{"their own", 13, li, "1"},
			{"one they've read", 4, li, "1"},
			{"one about a deleted announcement", 2, li, "1"},
			{"someone else's", 10, li, "0"},
			{"one that isn't there", 999, li, "0"},
		} {
			equal(db.T, test.what, db.value(path, test.id, test.student), test.want)
		}
	},
	"notifications/update/UPDATE_notification_read.sql": func(db *testDB) {
		const path = "notifications/update/UPDATE_notification_read.sql"
		later := db.at(loadTime.Add(hour))
		equal(db.T, "read one", db.run(path, true, 13, li), int64(1))
		equal(db.T, "read it again later", later.run(path, true, 13, li), int64(0))
		equal(db.T, "when it was read", db.readAt(13), &loadTime)
		equal(db.T, "mark it unread", db.run(path, false, 13, li), int64(1))
		equal(db.T, "mark it unread again", db.run(path, false, 13, li), int64(0))
		equal(db.T, "when it was read, once it's unread", db.readAt(13), (*time.Time)(nil))

		equal(db.T, "someone else's", db.run(path, true, 10, li), int64(0))
		equal(db.T, "when Kyle read number 10", db.readAt(10), (*time.Time)(nil))
		equal(db.T, "one that isn't there", db.run(path, true, 999, li), int64(0))
		equal(db.T, "read notifications", db.count("notifications WHERE read_at IS NOT NULL"), 2) // the seed's
	},
	"notifications/update/UPDATE_my_notifications_read.sql": func(db *testDB) {
		const path = "notifications/update/UPDATE_my_notifications_read.sql"
		// Li has 2, 4 (read), 8 and 13.
		equal(db.T, "marked up to 8", db.run(path, li, 8), int64(2))
		equal(db.T, "8, the last of them", db.readAt(8), &loadTime)
		equal(db.T, "13, which is newer", db.readAt(13), (*time.Time)(nil))
		dayAgo := loadTime.Add(-1 * days)
		equal(db.T, "4, which was read already", db.readAt(4), &dayAgo)
		equal(db.T, "marked in all", db.run(path, li, allIDs), int64(1))
		equal(db.T, "marked again", db.run(path, li, allIDs), int64(0))
		equal(db.T, "read by someone else", db.count("notifications WHERE read_at IS NOT NULL AND fk_recipient_id <> ?", li), 1) // Kyle's, in the seed
	},
	"notifications/create/INSERT_notifications.sql": func(db *testDB) {
		const path = "notifications/create/INSERT_notifications.sql"
		type sent struct {
			To           string     `db:"fk_recipient_id"`
			Type         string     `db:"type"`
			Club         int        `db:"fk_club_id"`
			Actor        string     `db:"fk_actor_id"`
			Announcement int        `db:"fk_announcement_id"`
			CreatedAt    time.Time  `db:"created_at"`
			ReadAt       *time.Time `db:"read_at"`
		}
		// send returns the rows it added, in the order it added them. That has to be by
		// student (see the query), so every list below is in that order.
		send := func(actor, clubs string) []sent {
			db.Helper()
			var last int
			db.rawGet(&last, "SELECT MAX(id) FROM notifications")
			affected := db.run(path, "announcement.posted", hunterCS, actor, registration, clubs, actor)
			rows := []sent{}
			if err := db.client.conn.Select(&rows, `SELECT fk_recipient_id, type, fk_club_id, fk_actor_id, fk_announcement_id, created_at, read_at
				FROM notifications WHERE id > ? ORDER BY id`, last); err != nil {
				db.Fatal(err)
			}
			equal(db.T, "affected rows", affected, int64(len(rows)))
			return rows
		}
		told := func(actor, clubs string) []string {
			db.Helper()
			names := []string{}
			for _, row := range send(actor, clubs) {
				names = append(names, row.To)
			}
			return names
		}
		equal(db.T, "a club with two owners and a member", send(shohruz, "[3]"), []sent{
			{li, "announcement.posted", hunterCS, shohruz, registration, loadTime, nil},
			{david, "announcement.posted", hunterCS, shohruz, registration, loadTime, nil},
		})
		equal(db.T, "two clubs that share Li", told(david, "[3, 2]"), []string{kelly, noEmail, kyle, shohruz, anthony, sophia, li})
		equal(db.T, "a club listed twice", told(shohruz, "[3, 3]"), []string{li, david})
		equal(db.T, "someone from outside the club", told(kelly, "[3]"), []string{shohruz, li, david})
		equal(db.T, "a club whose only member caused it", told(nina, "[5]"), []string{})
		equal(db.T, "a club that isn't there", told(kelly, "[999]"), []string{})
		equal(db.T, "no clubs", told(kelly, "[]"), []string{})

		before := db.count("notifications")
		db.fails(errNoParent, "fk_notifications_announcement", path, "announcement.posted", hunterCS, shohruz, noAnnouncement, "[3]", shohruz)
		db.fails(errNoParent, "fk_notifications_club", path, "announcement.posted", noClub, shohruz, registration, "[3]", shohruz)
		db.fails(errTooLong, "type", path, strings.Repeat("x", 41), hunterCS, shohruz, registration, "[3]", shohruz)
		equal(db.T, "notifications after three refusals", db.count("notifications"), before)
	},
}

// Telling one club's members mustn't hold up the students who are joining other clubs.
func TestNotifyingLeavesOtherClubsAlone(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	db.commit(func(tx runner) error {
		if err := tx.must("notifications/create/INSERT_notifications.sql", "announcement.posted", gwc, kelly, welcome, "[2]", kelly); err != nil {
			return err
		}
		// GWC's notifications are written but not committed.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := db.client.Exec(ctx, NewQuery("clubs/members/create/INSERT_club_member.sql", music, li))
		return err
	})
	equal(t, "Music's members", db.roles(music), map[string]string{ryan: "owner", li: "member"})
	equal(t, "Kyle's unread notifications", db.notificationIDs(kyle, allIDs, true, 50)[1:], []int{10})
}
