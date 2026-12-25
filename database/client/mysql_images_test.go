package client

import (
	"fmt"
	"time"
)

type imageRow struct {
	ID        string  `db:"id"`
	ClubID    *int    `db:"fk_club_id"`
	Purpose   string  `db:"purpose"`
	ObjectKey string  `db:"object_key"`
	Mimetype  string  `db:"mimetype"`
	AltText   *string `db:"alt_text"`
}

const newImage = "b0000000-0000-0000-0000-000000000001"

// deletedAt returns when an image was soft-deleted, or nil.
func (db *testDB) deletedAt(image string) *time.Time {
	db.Helper()
	var at *time.Time
	db.rawGet(&at, "SELECT deleted_at FROM images WHERE id = ?", image)
	return at
}

// uses counts the references to an image: logos, flyers and galleries.
func (db *testDB) uses(image string) [3]int {
	db.Helper()
	return [3]int{
		db.count("clubs WHERE fk_logo_id = ?", image),
		db.count("events WHERE fk_thumbnail_id = ?", image),
		db.count("event_images WHERE fk_image_id = ?", image),
	}
}

func (db *testDB) purgeable(batch int) []string {
	db.Helper()
	ids := []string{}
	var rows []struct {
		ID        string `db:"id"`
		ObjectKey string `db:"object_key"`
	}
	if err := db.choose(&rows, NewQuery("images/purge/SELECT_purgeable_images.sql", batch)); err != nil {
		db.Fatal(err)
	}
	for _, row := range rows {
		equal(db.T, "object key of "+row.ID, row.ObjectKey, objectKeys[row.ID])
		ids = append(ids, row.ID)
	}
	return ids
}

var imageQueryTests = map[string]func(*testDB){
	"images/create/INSERT_image.sql": func(db *testDB) {
		const path = "images/create/INSERT_image.sql"
		db.run(path, newImage, gwc, kelly, "event-image", "events/2/images/new.png", "new.png", "image/png", "People coding")
		db.run(path, noImage, gwc, nil, "club-thumbnail", "clubs/2/thumbnails/new.png", nil, "image/png", nil)
		var got imageRow
		db.read(&got, "images/get/SELECT_image.sql", newImage)
		equal(db.T, "the image", got, imageRow{newImage, ptr(gwc), "event-image", "events/2/images/new.png", "image/png", ptr("People coding")})
		equal(db.T, "the rest of it", db.count("images WHERE id = ? AND fk_uploaded_by = ? AND filename = 'new.png' AND created_at = CURRENT_TIMESTAMP AND deleted_at IS NULL", newImage, kelly), 1)
		equal(db.T, "one with nothing optional", db.count("images WHERE id = ? AND fk_uploaded_by IS NULL AND filename IS NULL AND alt_text IS NULL", noImage), 1)
		db.fails(errDuplicate, "uq_images_object_key", path, nobody, gwc, kelly, "event-image", objectKeys[gwcLogo], nil, "image/png", nil)
		db.fails(errNoParent, "fk_images_club", path, nobody, noClub, kelly, "event-image", "x", nil, "image/png", nil)
	},
	"images/get/SELECT_image.sql": func(db *testDB) {
		const path = "images/get/SELECT_image.sql"
		var got imageRow
		db.read(&got, path, hackathonFlyer)
		equal(db.T, "the image", got, imageRow{hackathonFlyer, ptr(hunterCS), "event-thumbnail", objectKeys[hackathonFlyer], "image/png", ptr("Fall Community Hackathon poster")})
		db.noRow(path, oldHackathonPic) // deleted
		db.noRow(path, noImage)
	},
	"images/release/UPDATE_image_soft_delete_if_unused.sql": func(db *testDB) {
		const path = "images/release/UPDATE_image_soft_delete_if_unused.sql"
		// A logo, a flyer, a photo in two galleries, and a deleted event's flyer, which
		// a restore would bring back.
		for _, image := range []string{gwcLogo, hackathonFlyer, groupPhoto, auditionsFlyer} {
			equal(db.T, "release "+image, db.run(path, image), int64(0))
		}
		// The kickoff's flyer is also in its gallery, so it takes two steps to be unused.
		db.raw("UPDATE events SET fk_thumbnail_id = NULL WHERE id = ?", kickoff)
		equal(db.T, "still in a gallery", db.run(path, kickoffFlyer), int64(0))
		db.raw("DELETE FROM event_images WHERE fk_image_id = ?", kickoffFlyer)
		equal(db.T, "no longer used", db.run(path, kickoffFlyer), int64(1))
		equal(db.T, "deleted at", db.deletedAt(kickoffFlyer), &loadTime)
		// The group photo leaves one gallery and stays in the other.
		db.raw("DELETE FROM event_images WHERE fk_event_id = ? AND fk_image_id = ?", kickoff, groupPhoto)
		equal(db.T, "still in the other gallery", db.run(path, groupPhoto), int64(0))
		equal(db.T, "deleted already", db.run(path, oldHackathonPic), int64(0))
		equal(db.T, "images deleted", db.count("images WHERE deleted_at IS NOT NULL"), 3)
	},
	"images/delete/UPDATE_clubs_clear_logo.sql": func(db *testDB) {
		const path = "images/delete/UPDATE_clubs_clear_logo.sql"
		db.raw("UPDATE clubs SET fk_logo_id = ? WHERE id = ?", gwcLogo, cooking)
		equal(db.T, "clubs cleared", db.run(path, gwcLogo), int64(2))
		equal(db.T, "uses left", db.uses(gwcLogo), [3]int{})
		equal(db.T, "another logo's uses", db.uses(csLogo), [3]int{1, 0, 0})
	},
	"images/delete/UPDATE_events_clear_thumbnail.sql": func(db *testDB) {
		const path = "images/delete/UPDATE_events_clear_thumbnail.sql"
		db.raw("UPDATE events SET fk_thumbnail_id = ? WHERE id = ?", hackathonFlyer, musicNight) // deleted
		equal(db.T, "events cleared", db.run(path, hackathonFlyer), int64(2))
		equal(db.T, "uses left", db.uses(hackathonFlyer), [3]int{})
		equal(db.T, "another flyer's uses", db.uses(kickoffFlyer), [3]int{0, 1, 1})
	},
	"images/delete/DELETE_event_image_links.sql": func(db *testDB) {
		equal(db.T, "links removed", db.run("images/delete/DELETE_event_image_links.sql", groupPhoto), int64(2))
		equal(db.T, "uses left", db.uses(groupPhoto), [3]int{})
		equal(db.T, "another photo's uses", db.uses(roomPhoto), [3]int{0, 0, 1})
	},
	"images/delete/UPDATE_image_soft_delete.sql": func(db *testDB) {
		const path = "images/delete/UPDATE_image_soft_delete.sql"
		equal(db.T, "delete", db.run(path, roomPhoto), int64(1))
		equal(db.T, "deleted at", db.deletedAt(roomPhoto), &loadTime)
		equal(db.T, "delete again later", db.at(loadTime.Add(hour)).run(path, roomPhoto), int64(0))
		equal(db.T, "still deleted when it first was", db.deletedAt(roomPhoto), &loadTime)
		equal(db.T, "images deleted", db.count("images WHERE deleted_at IS NOT NULL"), 3)
	},
	"images/purge/SELECT_purgeable_images.sql": func(db *testDB) {
		equal(db.T, "purgeable", db.purgeable(10), []string{oldLogo})
		// The other deleted image was deleted 2 days ago.
		end := loadTime.Add(28 * days)
		equal(db.T, "at 30 days", db.at(end).purgeable(10), []string{oldLogo})
		equal(db.T, "past 30 days", db.at(end.Add(time.Second)).purgeable(10), []string{oldLogo, oldHackathonPic})
		equal(db.T, "a batch of one, oldest first", db.at(end.Add(time.Second)).purgeable(1), []string{oldLogo})
		// Nothing still referenced, whatever its deleted_at says.
		db.raw("UPDATE images SET deleted_at = CURRENT_TIMESTAMP - INTERVAL 50 DAY WHERE id IN (?, ?, ?)", gwcLogo, hackathonFlyer, groupPhoto)
		equal(db.T, "with referenced images", db.purgeable(10), []string{oldLogo})
	},
	"images/purge/DELETE_purged_image.sql": func(db *testDB) {
		const path = "images/purge/DELETE_purged_image.sql"
		equal(db.T, "an image in use", db.run(path, roomPhoto), int64(0))
		equal(db.T, "one deleted 2 days ago", db.run(path, oldHackathonPic), int64(0))
		equal(db.T, "the same one at 30 days", db.at(loadTime.Add(28*days)).run(path, oldHackathonPic), int64(0))
		equal(db.T, "one deleted 40 days ago", db.run(path, oldLogo), int64(1))
		equal(db.T, "images", db.count("images"), 9)
		db.raw("UPDATE images SET deleted_at = CURRENT_TIMESTAMP - INTERVAL 50 DAY WHERE id = ?", groupPhoto)
		db.fails(errReferenced, "fk_event_images_image", path, groupPhoto)
	},
}

// releasePurgeableImages tests UPDATE_images_of_purgeable_events.sql. The auditions event,
// deleted 45 days ago, is the only purgeable one. It has a flyer and one photo.
func releasePurgeableImages(db *testDB) {
	const path = "events/purge/UPDATE_images_of_purgeable_events.sql"
	purgedAt := loadTime.Add(-45 * days)
	reset := func() {
		db.raw("UPDATE images SET deleted_at = NULL WHERE id IN (?, ?)", auditionsFlyer, stagePhoto)
		db.raw("UPDATE events SET fk_thumbnail_id = NULL WHERE id = ?", musicNight)
		db.raw("UPDATE events SET fk_thumbnail_id = NULL WHERE id = ?", demoDay)
		db.raw("UPDATE clubs SET fk_logo_id = NULL WHERE id = ?", drama)
		db.raw("DELETE FROM event_images WHERE fk_event_id <> ? AND fk_image_id IN (?, ?)", auditions, auditionsFlyer, stagePhoto)
	}
	equal(db.T, "unshared images", db.run(path), int64(2))
	equal(db.T, "the flyer", db.deletedAt(auditionsFlyer), &purgedAt)
	equal(db.T, "the photo", db.deletedAt(stagePhoto), &purgedAt)
	equal(db.T, "images deleted", db.count("images WHERE deleted_at IS NOT NULL"), 4)
	equal(db.T, "an image deleted already", db.deletedAt(oldLogo), ptr(loadTime.Add(-40*days)))

	for _, image := range []string{auditionsFlyer, stagePhoto} {
		for use, statement := range map[string]string{
			"a club's logo":                fmt.Sprintf("UPDATE clubs SET fk_logo_id = ? WHERE id = %d", drama),
			"a live event's flyer":         fmt.Sprintf("UPDATE events SET fk_thumbnail_id = ? WHERE id = %d", demoDay),
			"a live event's gallery":       fmt.Sprintf("INSERT INTO event_images (fk_image_id, fk_event_id) VALUES (?, %d)", demoDay),
			"a restorable event's flyer":   fmt.Sprintf("UPDATE events SET fk_thumbnail_id = ? WHERE id = %d", musicNight),
			"a restorable event's gallery": fmt.Sprintf("INSERT INTO event_images (fk_image_id, fk_event_id) VALUES (?, %d)", musicNight),
		} {
			reset()
			db.raw(statement, image)
			equal(db.T, image+", also "+use, db.run(path), int64(1)) // only the other one
			equal(db.T, image+" kept as "+use, db.deletedAt(image), (*time.Time)(nil))
		}
		// Past 30 days the music night is purgeable too, so sharing with it keeps nothing.
		reset()
		db.raw(fmt.Sprintf("UPDATE events SET fk_thumbnail_id = ? WHERE id = %d", musicNight), image)
		equal(db.T, image+", at 30 days", db.at(loadTime.Add(27*days)).run(path), int64(1))
		equal(db.T, image+", shared by two purgeable events", db.at(loadTime.Add(27*days+time.Second)).run(path), int64(1))
	}
}
