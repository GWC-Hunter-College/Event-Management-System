package client

import (
	"strings"
	"time"
)

func (db *testDB) announcement(id int) announcementRow {
	db.Helper()
	var row announcementRow
	db.read(&row, "announcements/read/SELECT_announcement.sql", id, false)
	return row
}

func registrationRow() announcementRow {
	posted := loadTime.Add(-2 * days)
	return announcementRow{
		ID: registration, AuthorID: ptr(shohruz), Title: "HunterHacks registration is open", Body: ptr("Sign up by Friday. Teams of up to four."),
		Status: "posted", PostedAt: &posted, CreatedAt: posted, UpdatedAt: posted,
		OwnerClubID: ptr(hunterCS), OwnerClubName: ptr("Hunter CS Club"), OwnerLogoObjectKey: ptr(objectKeys[csLogo]),
		Associates: associates{{gwc, "Girls Who Code @ Hunter", ptr(objectKeys[gwcLogo])}, {robotics, "Robotics Club", nil}},
	}
}

var announcementQueryTests = map[string]func(*testDB){
	"announcements/read/SELECT_announcement.sql": func(db *testDB) {
		const path = "announcements/read/SELECT_announcement.sql"
		public, managed := []int{}, []int{}
		for _, id := range []int{registration, roomChange, mentorship, hoursCancelled, welcome, auditionsNews, noAnnouncement} {
			public = append(public, db.announcementIDs(path, id, true)...)
			managed = append(managed, db.announcementIDs(path, id, false)...)
		}
		equal(db.T, "public reads", public, []int{registration, roomChange, welcome})
		equal(db.T, "managers' reads", managed, []int{registration, roomChange, mentorship, welcome})
		equal(db.T, "a shared announcement", db.announcement(registration), registrationRow())
		equal(db.T, "a draft with no body", db.announcement(mentorship), announcementRow{
			ID: mentorship, AuthorID: ptr(anthony), Title: "Mentorship sign-ups", Status: "draft",
			CreatedAt: loadTime.Add(-3 * days), UpdatedAt: loadTime.Add(-3 * hour),
			OwnerClubID: ptr(gwc), OwnerClubName: ptr("Girls Who Code @ Hunter"), OwnerLogoObjectKey: ptr(objectKeys[gwcLogo]),
			Associates: associates{},
		})
	},
	"announcements/read/SELECT_announcement_status.sql": func(db *testDB) {
		const path = "announcements/read/SELECT_announcement_status.sql"
		equal(db.T, "a draft", db.value(path, mentorship), "draft")
		equal(db.T, "a posted one", db.value(path, welcome), "posted")
		db.noRow(path, hoursCancelled) // deleted
		db.noRow(path, noAnnouncement)
	},
	"announcements/create/INSERT_announcement.sql": func(db *testDB) {
		const path = "announcements/create/INSERT_announcement.sql"
		title := strings.Repeat("é", 255)
		_, posted, err := db.exec(NewQuery(path, kelly, title, "Hello.", "posted"))
		if err != nil {
			db.Fatal(err)
		}
		_, draft, err := db.exec(NewQuery(path, kelly, "Later", nil, "draft"))
		if err != nil {
			db.Fatal(err)
		}
		equal(db.T, "created as posted", db.announcement(int(posted)), announcementRow{
			ID: int(posted), AuthorID: ptr(kelly), Title: title, Body: ptr("Hello."), Status: "posted",
			PostedAt: &loadTime, CreatedAt: loadTime, UpdatedAt: loadTime, Associates: associates{},
		})
		equal(db.T, "created as a draft", db.announcement(int(draft)), announcementRow{
			ID: int(draft), AuthorID: ptr(kelly), Title: "Later", Status: "draft",
			CreatedAt: loadTime, UpdatedAt: loadTime, Associates: associates{},
		})
		db.fails(errTooLong, "title", path, kelly, title+"x", "Hello.", "draft") // refused, not cut short
		db.fails(errEnum, "status", path, kelly, "x", "Hello.", "cancelled")
		db.fails(errNoParent, "fk_announcements_author", path, nobody, "x", "Hello.", "draft")
		equal(db.T, "announcements", db.count("announcements"), 8)
	},
	"announcements/create/INSERT_announcement_club_link.sql": func(db *testDB) {
		const path = "announcements/create/INSERT_announcement_club_link.sql"
		db.run(path, roomChange, robotics, false)
		got := db.announcement(roomChange)
		equal(db.T, "the owner", got.OwnerClubID, ptr(gwc))
		equal(db.T, "the co-owners", got.Associates, associates{{robotics, "Robotics Club", nil}})
		db.fails(errDuplicate, "uq_announcements_to_clubs_one_owner", path, roomChange, math, true)
		db.fails(errNoParent, "fk_announcements_to_clubs_club", path, roomChange, noClub, false)
	},
	"announcements/update/SELECT_announcement_for_update.sql": func(db *testDB) {
		const path = "announcements/update/SELECT_announcement_for_update.sql"
		type forUpdate struct {
			ID          int     `db:"id"`
			Title       string  `db:"title"`
			Body        *string `db:"body"`
			Status      string  `db:"status"`
			OwnerClubID *int    `db:"owner_club_id"`
		}
		var shared, draft forUpdate
		db.read(&shared, path, registration)
		equal(db.T, "a shared one", shared, forUpdate{registration, "HunterHacks registration is open", ptr("Sign up by Friday. Teams of up to four."), "posted", ptr(hunterCS)})
		db.read(&draft, path, mentorship)
		equal(db.T, "a draft", draft, forUpdate{mentorship, "Mentorship sign-ups", nil, "draft", ptr(gwc)})
		db.noRow(path, hoursCancelled) // deleted
		db.noRow(path, noAnnouncement)
	},
	"announcements/update/UPDATE_announcement.sql": func(db *testDB) {
		const path = "announcements/update/UPDATE_announcement.sql"
		equal(db.T, "affected", db.run(path, "Registration closed", "See you there.", registration), int64(1))
		want := registrationRow() // still posted when it was
		want.Title, want.Body, want.UpdatedAt = "Registration closed", ptr("See you there."), loadTime
		equal(db.T, "the announcement", db.announcement(registration), want)

		db.at(loadTime.Add(hour)).run(path, "Registration closed", "See you there.", registration)
		equal(db.T, "updated_at after the same values", db.announcement(registration).UpdatedAt, loadTime.Add(hour))
		equal(db.T, "another announcement", db.announcement(roomChange).Title, "Meeting moved to Room 715")
		equal(db.T, "a deleted one", db.run(path, "x", nil, hoursCancelled), int64(0))
	},
	"announcements/update/DELETE_announcement_associates.sql": func(db *testDB) {
		const path = "announcements/update/DELETE_announcement_associates.sql"
		equal(db.T, "co-owners removed", db.run(path, registration), int64(2))
		want := registrationRow()
		want.Associates = associates{}
		equal(db.T, "the announcement", db.announcement(registration), want)
		equal(db.T, "one with none", db.run(path, roomChange), int64(0))
	},
	"announcements/update/UPDATE_announcement_status_posted.sql": func(db *testDB) {
		const path = "announcements/update/UPDATE_announcement_status_posted.sql"
		later := loadTime.Add(hour)
		for _, change := range []struct {
			from, status            string
			body, postedAt, deleted any
			affected                int64
			after                   string
			postedAfter             *time.Time
		}{
			{"a draft", "draft", "Hi", nil, nil, 1, "posted", &later},
			{"a draft with no body", "draft", nil, nil, nil, 0, "draft", nil},
			{"a draft with an empty body", "draft", "", nil, nil, 0, "draft", nil},
			{"a deleted draft", "draft", "Hi", nil, loadTime, 0, "draft", nil},
			{"a posted one", "posted", "Hi", loadTime, nil, 0, "posted", &loadTime},
		} {
			db.raw("UPDATE announcements SET status = ?, body = ?, posted_at = ?, deleted_at = ? WHERE id = ?",
				change.status, change.body, change.postedAt, change.deleted, mentorship)
			equal(db.T, "post "+change.from, db.at(later).run(path, mentorship), change.affected)
			var after struct {
				Status   string     `db:"status"`
				PostedAt *time.Time `db:"posted_at"`
			}
			db.rawGet(&after, "SELECT status, posted_at FROM announcements WHERE id = ?", mentorship)
			equal(db.T, change.from+": status after", after.Status, change.after)
			equal(db.T, change.from+": posted_at after", after.PostedAt, change.postedAfter)
		}
		equal(db.T, "an unknown one", db.run(path, noAnnouncement), int64(0))
		equal(db.T, "another announcement", db.announcement(registration), registrationRow())
	},
	"announcements/delete/UPDATE_announcement_soft_delete.sql": func(db *testDB) { db.checkSoftDelete(restorableAnnouncements) },
	"announcements/restore/UPDATE_announcement_restore.sql": func(db *testDB) {
		db.checkRestore(restorableAnnouncements)
		// It comes back as it was posted, not as posted now.
		equal(db.T, "posted_at", db.announcement(hoursCancelled).PostedAt, ptr(loadTime.Add(-8*days)))
	},
	"announcements/restore/SELECT_announcement_deletion.sql": func(db *testDB) { db.checkDeletion(restorableAnnouncements) },
	"announcements/purge/DELETE_purgeable_announcements.sql": func(db *testDB) {
		db.checkPurge(restorableAnnouncements)
		equal(db.T, "club links left", db.rawIDs("SELECT DISTINCT fk_announcement_id FROM announcements_to_clubs ORDER BY 1"),
			[]string{"1", "2", "3", "5"})
	},
}
