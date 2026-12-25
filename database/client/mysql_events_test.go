package client

import (
	"fmt"
	"slices"
	"time"
)

func hackathonRow() eventRow {
	return eventRow{
		ID: hackathon, AuthorID: ptr(shohruz), ThumbnailID: ptr(hackathonFlyer),
		ThumbnailObjectKey: ptr(objectKeys[hackathonFlyer]), AltText: ptr("Fall Community Hackathon poster"),
		Title: "Fall Community Hackathon", Location: ptr("Library Hall"), RSVPLink: ptr("https://events.example.edu/hackathon"),
		Status: "posted", StartDate: day(12, 13, 0), EndDate: day(13, 1, 0), Timezone: "America/New_York",
		CreatedAt: loadTime.Add(-10 * days), UpdatedAt: loadTime.Add(-2 * days),
		Description: ptr("A full-day hackathon co-hosted by the CS, Math and Robotics clubs."),
		OwnerClubID: ptr(hunterCS), OwnerClubName: ptr("Hunter CS Club"), OwnerLogoObjectKey: ptr(objectKeys[csLogo]),
		Associates: associates{{math, "Math Club", nil}, {robotics, "Robotics Club", nil}},
	}
}

func kickoffRow() eventRow {
	return eventRow{
		ID: kickoff, AuthorID: ptr(kelly), ThumbnailID: ptr(kickoffFlyer),
		ThumbnailObjectKey: ptr(objectKeys[kickoffFlyer]), AltText: ptr("Poster for the fall kickoff meeting"),
		Title: "Fall Kickoff Meeting", Location: ptr("Room 101"), RSVPLink: ptr("https://events.example.edu/kickoff"),
		Status: "posted", StartDate: day(-20, 21, 0), EndDate: day(-20, 23, 0), Timezone: "America/New_York",
		CreatedAt: loadTime.Add(-30 * days), UpdatedAt: loadTime.Add(-25 * days),
		Description: ptr("Meet the board and hear the plan for the semester."),
		ImageCount:  2, // three in the gallery, less the flyer
		OwnerClubID: ptr(gwc), OwnerClubName: ptr("Girls Who Code @ Hunter"), OwnerLogoObjectKey: ptr(objectKeys[gwcLogo]),
		Associates: associates{},
	}
}

func (db *testDB) event(id int) eventRow {
	db.Helper()
	rows := db.events("events/read/SELECT_event.sql", id, false)
	if len(rows) != 1 {
		db.Fatalf("event %d: %d rows", id, len(rows))
	}
	return rows[0]
}

// checkEventList checks a public event list's filters, order and paging. linked are the
// public events the list may return. first are the parameters before the shared ones.
func (db *testDB) checkEventList(path string, linked []int, first ...any) {
	db.Helper()
	args := func(rest ...any) []any { return append(slices.Clone(first), rest...) }
	only := func(events []int) []int {
		return slices.DeleteFunc(slices.Clone(events), func(id int) bool { return !slices.Contains(linked, id) })
	}
	for _, list := range []struct {
		what             string
		when, start, end any
		want             []int
	}{
		// Drafts (5, 6) and deleted events (8, 9) appear in none of these. The
		// cancelled festival does.
		{"everything, soonest first", nil, nil, nil, []int{orientation, kickoff, demoDay, officeHours, resume, festival, hackathon}},
		{"upcoming, with the one going on now", "upcoming", nil, nil, []int{officeHours, resume, festival, hackathon}},
		{"past, latest first", "past", nil, nil, []int{demoDay, kickoff, orientation}},
		{"from a day", nil, day(5, 0, 0), nil, []int{resume, festival, hackathon}},
		{"before an event's start", nil, nil, day(5, 22, 0), []int{orientation, kickoff, demoDay, officeHours}},
		{"up to just after its start", nil, nil, day(5, 22, 0).Add(time.Second), []int{orientation, kickoff, demoDay, officeHours, resume}},
		{"one day", nil, day(9, 0, 0), day(10, 0, 0), []int{festival}},
		{"the day it ended at 00:00", nil, day(10, 0, 0), day(11, 0, 0), []int{}},
		{"the hackathon's second day", nil, day(13, 0, 0), day(14, 0, 0), []int{hackathon}},
		{"from the hackathon's end", nil, day(13, 1, 0), nil, []int{}},
		{"inside an event", nil, day(0, 15, 0), day(0, 15, 1), []int{officeHours}},
		{"upcoming before a day", "upcoming", nil, day(9, 0, 0), []int{officeHours, resume}},
		{"past from a day", "past", day(-20, 0, 0), nil, []int{demoDay, kickoff}},
	} {
		equal(db.T, fmt.Sprintf("%s%v: %s", path, first, list.what),
			db.eventIDs(path, args(list.when, list.start, list.end, 50, 0)...), only(list.want))
	}

	// Pages count events, however many clubs each has, and never repeat or skip one.
	everything := only([]int{orientation, kickoff, demoDay, officeHours, resume, festival, hackathon})
	paged := []int{}
	for page := 0; page <= len(everything)/2; page++ {
		want := everything[min(2*page, len(everything)):min(2*page+2, len(everything))]
		got := db.eventIDs(path, args(nil, nil, nil, 2, 2*page)...)
		equal(db.T, fmt.Sprintf("%s%v: page %d of two", path, first, page), got, want)
		paged = append(paged, got...)
	}
	equal(db.T, fmt.Sprintf("%s%v: every page", path, first), paged, everything)
}

// status returns an event's status from the table, deleted or not.
func (db *testDB) status(table string, id int) string {
	db.Helper()
	var status string
	db.rawGet(&status, "SELECT status FROM "+table+" WHERE id = ?", id)
	return status
}

type deletionRow struct {
	DeletedAt    *time.Time `db:"deleted_at"`
	IsDeleted    bool       `db:"is_deleted"`
	IsRestorable bool       `db:"is_restorable"`
}

// restorable is a kind of row that can be soft-deleted, restored for 30 days, then purged.
type restorable struct {
	table                           string
	remove, restore, purge, explain string
	recent, old, live, unknown      int
	recentlyDeleted                 time.Time
}

var (
	restorableEvents = restorable{
		"events", "events/delete/UPDATE_event_soft_delete.sql", "events/restore/UPDATE_event_restore.sql",
		"events/purge/DELETE_purgeable_events.sql", "events/restore/SELECT_event_deletion.sql",
		musicNight, auditions, resume, noEvent, loadTime.Add(-3 * days),
	}
	restorableAnnouncements = restorable{
		"announcements", "announcements/delete/UPDATE_announcement_soft_delete.sql", "announcements/restore/UPDATE_announcement_restore.sql",
		"announcements/purge/DELETE_purgeable_announcements.sql", "announcements/restore/SELECT_announcement_deletion.sql",
		hoursCancelled, auditionsNews, roomChange, noAnnouncement, loadTime.Add(-5 * days),
	}
)

func (db *testDB) checkSoftDelete(kind restorable) {
	db.Helper()
	statuses := db.rawIDs("SELECT status FROM " + kind.table + " ORDER BY id")
	live := db.rawIDs("SELECT id FROM " + kind.table + " WHERE deleted_at IS NULL ORDER BY id")
	for i, id := range live { // in every status
		equal(db.T, "delete "+id, db.run(kind.remove, id), int64(1))
		equal(db.T, "rows left", db.count(kind.table+" WHERE deleted_at IS NULL"), len(live)-i-1)
	}
	equal(db.T, "deleted now", db.count(kind.table+" WHERE deleted_at = CURRENT_TIMESTAMP"), len(live))
	equal(db.T, "statuses", db.rawIDs("SELECT status FROM "+kind.table+" ORDER BY id"), statuses)
	equal(db.T, "delete again later", db.at(loadTime.Add(hour)).run(kind.remove, kind.live), int64(0))
	equal(db.T, "delete an unknown id", db.run(kind.remove, kind.unknown), int64(0))
	equal(db.T, "still deleted when it first was", db.count(kind.table+" WHERE id = ? AND deleted_at = CURRENT_TIMESTAMP", kind.live), 1)
}

func (db *testDB) checkRestore(kind restorable) {
	db.Helper()
	statuses := db.rawIDs("SELECT status FROM " + kind.table + " ORDER BY id")
	end := kind.recentlyDeleted.Add(30 * days)
	equal(db.T, "at 30 days", db.at(end).run(kind.restore, kind.recent), int64(0))
	equal(db.T, "past 30 days", db.at(end.Add(time.Second)).run(kind.restore, kind.recent), int64(0))
	equal(db.T, "a second before 30 days", db.at(end.Add(-time.Second)).run(kind.restore, kind.recent), int64(1))
	equal(db.T, "restored", db.count(kind.table+" WHERE id = ? AND deleted_at IS NULL", kind.recent), 1)
	equal(db.T, "statuses", db.rawIDs("SELECT status FROM "+kind.table+" ORDER BY id"), statuses)
	equal(db.T, "one that isn't deleted", db.run(kind.restore, kind.recent), int64(0))
	equal(db.T, "one deleted long ago", db.run(kind.restore, kind.old), int64(0))
	equal(db.T, "an unknown id", db.run(kind.restore, kind.unknown), int64(0))
	equal(db.T, "rows still deleted", db.rawIDs("SELECT id FROM "+kind.table+" WHERE deleted_at IS NOT NULL"), []string{fmt.Sprint(kind.old)})
}

func (db *testDB) checkDeletion(kind restorable) {
	db.Helper()
	read := func(db *testDB, id int) deletionRow {
		var row deletionRow
		db.read(&row, kind.explain, id)
		return row
	}
	deleted, end := &kind.recentlyDeleted, kind.recentlyDeleted.Add(30*days)
	equal(db.T, "deleted days ago", read(db, kind.recent), deletionRow{deleted, true, true})
	equal(db.T, "a second before 30 days", read(db.at(end.Add(-time.Second)), kind.recent), deletionRow{deleted, true, true})
	equal(db.T, "at 30 days", read(db.at(end), kind.recent), deletionRow{deleted, true, false})
	equal(db.T, "not deleted", read(db, kind.live), deletionRow{nil, false, false})
	db.noRow(kind.explain, kind.unknown)
}

// checkPurge checks that a purge removes a row only once it can't be restored.
func (db *testDB) checkPurge(kind restorable) {
	db.Helper()
	total, end := db.count(kind.table), kind.recentlyDeleted.Add(30*days)
	left := func() []string {
		return db.rawIDs("SELECT id FROM " + kind.table + " WHERE deleted_at IS NOT NULL ORDER BY id")
	}
	equal(db.T, "purged at first", db.run(kind.purge), int64(1))
	equal(db.T, "deleted rows left", left(), []string{fmt.Sprint(kind.recent)})
	equal(db.T, "purged again", db.run(kind.purge), int64(0))
	equal(db.T, "purged a second before 30 days", db.at(end.Add(-time.Second)).run(kind.purge), int64(0))
	equal(db.T, "purged at 30 days", db.at(end).run(kind.purge), int64(0))
	equal(db.T, "purged past 30 days", db.at(end.Add(time.Second)).run(kind.purge), int64(1))
	equal(db.T, "rows left", db.count(kind.table), total-2)
	equal(db.T, "deleted rows left at the end", left(), []string{})
}

var eventQueryTests = map[string]func(*testDB){
	"events/read/SELECT_events.sql": func(db *testDB) {
		const path = "events/read/SELECT_events.sql"
		db.checkEventList(path, allEvents, false)
		// Of the public events, only the festival is owned by an unverified club, Cooking.
		db.checkEventList(path, []int{kickoff, resume, hackathon, orientation, demoDay, officeHours}, true)
		equal(db.T, "a whole row with co-hosts", db.events(path, true, "upcoming", day(13, 0, 0), nil, 50, 0), []eventRow{hackathonRow()})
		equal(db.T, "a whole row with a gallery", db.events(path, true, "past", nil, day(-19, 0, 0), 1, 0), []eventRow{kickoffRow()})

		// It's the owner that counts, not a co-host.
		db.raw("DELETE FROM verified_clubs WHERE fk_club_id = ?", hunterCS)
		equal(db.T, "with Hunter CS unverified", db.eventIDs(path, true, nil, nil, nil, 50, 0), []int{orientation, kickoff, demoDay, resume})
		db.raw("INSERT INTO verified_clubs (fk_club_id) VALUES (?)", drama)
		equal(db.T, "with a verified co-host of the festival", db.eventIDs(path, true, nil, day(9, 0, 0), day(10, 0, 0), 50, 0), []int{})
		db.raw("DELETE FROM events_to_clubs WHERE fk_event_id = ?", kickoff)
		equal(db.T, "no owner at all, verified only", db.eventIDs(path, true, nil, nil, day(-19, 0, 0), 50, 0), []int{orientation})
		equal(db.T, "no owner at all", db.eventIDs(path, false, nil, nil, day(-19, 0, 0), 50, 0), []int{orientation, kickoff})

		// An event is upcoming until the moment it ends.
		end := loadTime.Add(2 * hour)
		for now, want := range map[time.Time][2][]int{
			end.Add(-time.Second): {{officeHours, resume, festival, hackathon}, {demoDay, kickoff, orientation}},
			end:                   {{resume, festival, hackathon}, {officeHours, demoDay, kickoff, orientation}},
		} {
			equal(db.T, "upcoming near an event's end", db.at(now).eventIDs(path, false, "upcoming", nil, nil, 50, 0), want[0])
			equal(db.T, "past near an event's end", db.at(now).eventIDs(path, false, "past", nil, nil, 50, 0), want[1])
		}

		// A zero-length event is in a range that starts with it, and not in one that ends there.
		noon := day(20, 12, 0)
		db.raw("INSERT INTO events (id, title, status, start_date, end_date) VALUES (30, 'x', 'posted', ?, ?)", noon, noon)
		equal(db.T, "from its start", db.eventIDs(path, false, nil, noon, nil, 50, 0), []int{30})
		equal(db.T, "up to its start", db.eventIDs(path, false, nil, day(20, 0, 0), noon, 50, 0), []int{})
		equal(db.T, "from just after it", db.eventIDs(path, false, nil, noon.Add(time.Second), nil, 50, 0), []int{})
	},
	"events/read/SELECT_event.sql": func(db *testDB) {
		const path = "events/read/SELECT_event.sql"
		public, managed := []int{}, []int{}
		for _, id := range append(slices.Clone(allEvents), noEvent) {
			public = append(public, db.eventIDs(path, id, true)...)
			managed = append(managed, db.eventIDs(path, id, false)...)
		}
		equal(db.T, "public reads", public, []int{kickoff, resume, hackathon, festival, orientation, demoDay, officeHours})
		equal(db.T, "managers' reads", managed, []int{kickoff, resume, hackathon, festival, gameNight, speakers, orientation, demoDay, officeHours})
		equal(db.T, "the kickoff", db.events(path, kickoff, true), []eventRow{kickoffRow()})
		equal(db.T, "the hackathon", db.event(hackathon), hackathonRow())
		// Nothing optional: no flyer, description, location or RSVP link.
		db.raw("UPDATE events SET fk_author_id = NULL WHERE id = ?", gameNight)
		equal(db.T, "a bare draft", db.event(gameNight), eventRow{
			ID: gameNight, Title: "Game Night", Status: "draft", StartDate: day(20, 22, 0), EndDate: day(21, 1, 0),
			Timezone: "America/New_York", CreatedAt: loadTime.Add(-3 * days), UpdatedAt: loadTime,
			OwnerClubID: ptr(gwc), OwnerClubName: ptr("Girls Who Code @ Hunter"), OwnerLogoObjectKey: ptr(objectKeys[gwcLogo]),
			Associates: associates{},
		})
	},
	"events/read/SELECT_event_status.sql": func(db *testDB) {
		const path = "events/read/SELECT_event_status.sql"
		equal(db.T, "a draft", db.value(path, gameNight), "draft")
		equal(db.T, "a posted event", db.value(path, resume), "posted")
		equal(db.T, "a cancelled event", db.value(path, festival), "cancelled")
		db.noRow(path, musicNight) // deleted
		db.noRow(path, noEvent)
	},
	"events/create/INSERT_event.sql": func(db *testDB) {
		const path = "events/create/INSERT_event.sql"
		start := day(3, 18, 0)
		_, draft, err := db.exec(NewQuery(path, kelly, "Study Hall", nil, nil, "draft", start, start.Add(hour), "America/New_York"))
		if err != nil {
			db.Fatal(err)
		}
		_, posted, err := db.exec(NewQuery(path, kyle, "Hack Night", "Room 2", "https://rsvp.example.com", "posted", start, start, "Europe/London"))
		if err != nil {
			db.Fatal(err)
		}
		equal(db.T, "the draft", db.event(int(draft)), eventRow{
			ID: int(draft), AuthorID: ptr(kelly), Title: "Study Hall", Status: "draft", StartDate: start, EndDate: start.Add(hour),
			Timezone: "America/New_York", CreatedAt: loadTime, UpdatedAt: loadTime, Associates: associates{},
		})
		equal(db.T, "the posted event", db.event(int(posted)), eventRow{
			ID: int(posted), AuthorID: ptr(kyle), Title: "Hack Night", Location: ptr("Room 2"), RSVPLink: ptr("https://rsvp.example.com"),
			Status: "posted", StartDate: start, EndDate: start, Timezone: "Europe/London", CreatedAt: loadTime, UpdatedAt: loadTime, Associates: associates{},
		})
		db.fails(errCheck, "chk_events_end_after_start", path, kelly, "x", nil, nil, "draft", start, start.Add(-hour), "UTC")
		db.fails(errEnum, "status", path, kelly, "x", nil, nil, "drafted", start, start, "UTC")
		db.fails(errNoParent, "fk_events_author", path, nobody, "x", nil, nil, "draft", start, start, "UTC")
	},
	"events/create/INSERT_event_description.sql": func(db *testDB) {
		const path = "events/create/INSERT_event_description.sql"
		db.run(path, demoDay, "Watch the robots.")
		equal(db.T, "the description", db.event(demoDay).Description, ptr("Watch the robots."))
		db.fails(errDuplicate, "event_descriptions.PRIMARY", path, demoDay, "Again.")
	},
	"events/create/INSERT_event_club_link.sql": func(db *testDB) {
		const path = "events/create/INSERT_event_club_link.sql"
		db.run(path, demoDay, hunterCS, false)
		got := db.event(demoDay)
		equal(db.T, "the owner", got.OwnerClubID, ptr(robotics))
		equal(db.T, "the co-hosts", got.Associates, associates{{hunterCS, "Hunter CS Club", ptr(objectKeys[csLogo])}})
		db.fails(errDuplicate, "uq_events_to_clubs_one_owner", path, demoDay, math, true)
		db.fails(errNoParent, "fk_events_to_clubs_club", path, demoDay, noClub, false)
	},
	"events/update/SELECT_event_for_update.sql": func(db *testDB) {
		const path = "events/update/SELECT_event_for_update.sql"
		var got, bare eventForUpdate
		db.read(&got, path, hackathon)
		equal(db.T, "the hackathon", got, eventForUpdate{
			hackathon, ptr(hackathonFlyer), "Fall Community Hackathon", ptr("Library Hall"), ptr("https://events.example.edu/hackathon"), "posted",
			day(12, 13, 0), day(13, 1, 0), "America/New_York", ptr("A full-day hackathon co-hosted by the CS, Math and Robotics clubs."), ptr(hunterCS), clubIDs{math, robotics},
		})
		db.read(&bare, path, gameNight)
		equal(db.T, "a bare draft", bare, eventForUpdate{
			gameNight, nil, "Game Night", nil, nil, "draft", day(20, 22, 0), day(21, 1, 0), "America/New_York", nil, ptr(gwc), clubIDs{},
		})
		db.noRow(path, musicNight) // deleted
		db.noRow(path, noEvent)
	},
	"events/update/UPDATE_event.sql": func(db *testDB) {
		const path = "events/update/UPDATE_event.sql"
		equal(db.T, "affected", db.run(path, "Hackathon", nil, nil, day(1, 1, 0), day(1, 2, 0), "UTC", hackathon), int64(1))
		want := hackathonRow()
		want.Title, want.Location, want.RSVPLink, want.Timezone = "Hackathon", nil, nil, "UTC"
		want.StartDate, want.EndDate, want.UpdatedAt = day(1, 1, 0), day(1, 2, 0), loadTime
		equal(db.T, "the hackathon", db.event(hackathon), want)
		equal(db.T, "another event", db.event(kickoff), kickoffRow())

		// Writing the same values back still bumps updated_at.
		later := db.at(loadTime.Add(hour))
		later.run(path, "Hackathon", nil, nil, day(1, 1, 0), day(1, 2, 0), "UTC", hackathon)
		equal(db.T, "updated_at", db.event(hackathon).UpdatedAt, loadTime.Add(hour))

		equal(db.T, "a deleted event", db.run(path, "x", nil, nil, day(1, 1, 0), day(1, 2, 0), "UTC", musicNight), int64(0))
		db.fails(errCheck, "chk_events_end_after_start", path, "x", nil, nil, day(1, 1, 0), day(1, 0, 0), "UTC", hackathon)
	},
	"events/update/UPSERT_event_description.sql": func(db *testDB) {
		const path = "events/update/UPSERT_event_description.sql"
		db.run(path, demoDay, "Watch the robots.") // no row yet
		db.run(path, kickoff, "New plan.")
		db.run(path, resume, nil)
		equal(db.T, "a new description", db.event(demoDay).Description, ptr("Watch the robots."))
		equal(db.T, "a changed description", db.event(kickoff).Description, ptr("New plan."))
		equal(db.T, "a cleared description", db.event(resume).Description, (*string)(nil))
		equal(db.T, "another event", db.event(hackathon), hackathonRow())
	},
	"events/update/DELETE_event_associates.sql": func(db *testDB) {
		const path = "events/update/DELETE_event_associates.sql"
		equal(db.T, "co-hosts removed", db.run(path, hackathon), int64(2))
		want := hackathonRow()
		want.Associates = associates{}
		equal(db.T, "the hackathon", db.event(hackathon), want)
		equal(db.T, "an event with none", db.run(path, kickoff), int64(0))
		equal(db.T, "another event's co-hosts", len(db.event(festival).Associates), 2)
	},
	"events/update/UPDATE_event_status_posted.sql": func(db *testDB) {
		db.checkEventStatusChange("events/update/UPDATE_event_status_posted.sql", "posted", map[string]bool{
			"draft": true, "cancelled": true, "posted": false,
			"draft with no location": false, "draft with an empty location": false, "cancelled with no location": false,
			"deleted draft": false, "deleted cancelled": false,
		})
	},
	"events/update/UPDATE_event_status_cancelled.sql": func(db *testDB) {
		db.checkEventStatusChange("events/update/UPDATE_event_status_cancelled.sql", "cancelled", map[string]bool{
			"posted": true, "draft": false, "cancelled": false, "deleted posted": false,
		})
	},
	"events/delete/UPDATE_event_soft_delete.sql": func(db *testDB) { db.checkSoftDelete(restorableEvents) },
	"events/restore/UPDATE_event_restore.sql":    func(db *testDB) { db.checkRestore(restorableEvents) },
	"events/restore/SELECT_event_deletion.sql":   func(db *testDB) { db.checkDeletion(restorableEvents) },
	"events/purge/DELETE_purgeable_events.sql":   purgeEvents,
	"events/thumbnails/confirm/UPDATE_event_thumbnail.sql": func(db *testDB) {
		const path = "events/thumbnails/confirm/UPDATE_event_thumbnail.sql"
		equal(db.T, "a new flyer", db.run(path, roomPhoto, kickoff), int64(1))
		got := db.event(kickoff)
		equal(db.T, "the flyer", []*string{got.ThumbnailID, got.ThumbnailObjectKey, got.AltText},
			[]*string{ptr(roomPhoto), ptr(objectKeys[roomPhoto]), ptr("Students at laptops in Room 101")})
		equal(db.T, "another event", db.event(hackathon), hackathonRow())
		equal(db.T, "a deleted event", db.run(path, roomPhoto, musicNight), int64(0))
		db.fails(errNoParent, "fk_events_thumbnail", path, noImage, kickoff)
	},
	"events/images/list/SELECT_event_images.sql": func(db *testDB) {
		room := galleryRow{roomPhoto, "image/jpeg", objectKeys[roomPhoto], ptr("Students at laptops in Room 101")}
		group := galleryRow{groupPhoto, "image/jpeg", objectKeys[groupPhoto], nil}
		equal(db.T, "the kickoff's gallery, without its flyer", db.gallery(kickoff), []galleryRow{room, group})
		equal(db.T, "demo day's gallery", db.gallery(demoDay), []galleryRow{group})
		equal(db.T, "no gallery", db.gallery(resume), []galleryRow(nil))
		equal(db.T, "a deleted event", db.gallery(auditions), []galleryRow(nil))
		// In the order they were added, not the order of their ids.
		db.raw("UPDATE event_images SET created_at = CURRENT_TIMESTAMP WHERE fk_event_id = ? AND fk_image_id = ?", kickoff, roomPhoto)
		equal(db.T, "a gallery in a new order", db.gallery(kickoff), []galleryRow{group, room})
	},
	"events/images/confirm/INSERT_event_image.sql": func(db *testDB) {
		const path = "events/images/confirm/INSERT_event_image.sql"
		db.run(path, demoDay, roomPhoto)
		equal(db.T, "demo day's image count", db.event(demoDay).ImageCount, 2)
		equal(db.T, "the last photo added", db.gallery(demoDay)[1].ID, roomPhoto)
		db.fails(errDuplicate, "event_images.PRIMARY", path, demoDay, roomPhoto)
		db.fails(errNoParent, "fk_event_images_image", path, demoDay, noImage)
	},
	"events/purge/UPDATE_images_of_purgeable_events.sql": releasePurgeableImages,
}

type eventForUpdate struct {
	ID          int       `db:"id"`
	ThumbnailID *string   `db:"fk_thumbnail_id"`
	Title       string    `db:"title"`
	Location    *string   `db:"location"`
	RSVPLink    *string   `db:"rsvp_link"`
	Status      string    `db:"status"`
	StartDate   time.Time `db:"start_date"`
	EndDate     time.Time `db:"end_date"`
	Timezone    string    `db:"timezone"`
	Description *string   `db:"description"`
	OwnerClubID *int      `db:"owner_club_id"`
	Associates  clubIDs   `db:"associate_club_ids"`
}

type galleryRow struct {
	ID        string  `db:"image_id"`
	Mimetype  string  `db:"mimetype"`
	ObjectKey string  `db:"object_key"`
	AltText   *string `db:"alt_text"`
}

func (db *testDB) gallery(event int) []galleryRow {
	db.Helper()
	var rows []galleryRow
	if err := db.choose(&rows, NewQuery("events/images/list/SELECT_event_images.sql", event)); err != nil {
		db.Fatal(err)
	}
	return rows
}

// checkEventStatusChange tries a status query on an event in each starting state.
func (db *testDB) checkEventStatusChange(path, to string, allowed map[string]bool) {
	db.Helper()
	states := map[string]struct {
		status   string
		location any
		deleted  any
	}{
		"draft":                        {"draft", "Room 1", nil},
		"posted":                       {"posted", "Room 1", nil},
		"cancelled":                    {"cancelled", "Room 1", nil},
		"draft with no location":       {"draft", nil, nil},
		"draft with an empty location": {"draft", "", nil},
		"cancelled with no location":   {"cancelled", nil, nil},
		"deleted draft":                {"draft", "Room 1", loadTime},
		"deleted posted":               {"posted", "Room 1", loadTime},
		"deleted cancelled":            {"cancelled", "Room 1", loadTime},
	}
	others := db.rawIDs("SELECT status FROM events WHERE id <> ? ORDER BY id", resume)
	for name, change := range allowed {
		from := states[name]
		db.raw("UPDATE events SET status = ?, location = ?, deleted_at = ? WHERE id = ?", from.status, from.location, from.deleted, resume)
		affected, want := int64(0), from.status
		if change {
			affected, want = 1, to
		}
		equal(db.T, name+" to "+to, db.run(path, resume), affected)
		equal(db.T, name+": status after", db.status("events", resume), want)
	}
	equal(db.T, "an unknown event", db.run(path, noEvent), int64(0))
	equal(db.T, "other events' statuses", db.rawIDs("SELECT status FROM events WHERE id <> ? ORDER BY id", resume), others)
}

func purgeEvents(db *testDB) {
	db.raw("INSERT INTO event_tags VALUES (?, 'theatre')", auditions)
	db.checkPurge(restorableEvents)
	// Everything that belonged to the purged events goes with them.
	for _, table := range []string{"event_descriptions", "event_tags", "events_to_clubs", "event_images"} {
		equal(db.T, table+" left behind", db.count(table+" WHERE fk_event_id IN (?, ?)", auditions, musicNight), 0)
	}
	equal(db.T, "the kickoff", db.event(kickoff), kickoffRow())
	equal(db.T, "images", db.count("images"), 10)
}
