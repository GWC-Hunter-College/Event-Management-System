package client

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// These tests run the flows in "Transactions" in database/README.md, in that order, as
// real transactions. Each flow is a step function, so that one test can commit it, and
// allOrNothing can stop it after every one of its writes.
type step = func(tx runner) error

var errRefused = errors.New("refused: 0 rows affected")

// do runs statements in order, and stops at the first error.
func (r runner) do(queries ...Query) error {
	for _, query := range queries {
		if _, _, err := r.exec(query); err != nil {
			return fmt.Errorf("%s: %w", query.Filepath, err)
		}
	}
	return nil
}

// must runs a statement that the flow gives up on when it affects 0 rows.
func (r runner) must(path string, args ...any) error {
	affected, _, err := r.exec(NewQuery(path, args...))
	if err == nil && affected == 0 {
		err = fmt.Errorf("%s: %w", path, errRefused)
	}
	return err
}

// record is the last write of every flow that changes a club or an event: its entry in the
// edit history.
func (r runner) record(entity string, id any, action string) error {
	return r.do(NewQuery("audit/create/INSERT_audit_entry.sql", entity, id, "Its name", action, kelly, "owner", "[2]", nil, nil))
}

// TestWithTxOnMySQL covers what a mock can't: what other connections see. The flows below
// all run through WithTx too.
func TestWithTxOnMySQL(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	rename := func(tx *Tx, title string) error {
		_, err := tx.Exec(ctx, NewQuery("events/update/UPDATE_event.sql", title, nil, nil, day(1, 0, 0), day(2, 0, 0), "UTC", resume))
		return err
	}

	db := newDB(t)
	if err := db.client.WithTx(ctx, func(tx *Tx) error {
		if err := rename(tx, "Renamed"); err != nil {
			return err
		}
		equal(t, "the title other connections see before the commit", db.event(resume).Title, "Resume Workshop")
		var inside eventRow
		if err := tx.Get(ctx, &inside, NewQuery("events/read/SELECT_event.sql", resume, false)); err != nil {
			return err
		}
		equal(t, "the title inside the transaction", inside.Title, "Renamed")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	equal(t, "the title after the commit", db.event(resume).Title, "Renamed")

	before := db.data()
	if err := db.client.WithTx(ctx, func(tx *Tx) error { return errors.Join(rename(tx, "Refused"), errRefused) }); !errors.Is(err, errRefused) {
		t.Errorf("error = %v, want %v", err, errRefused)
	}
	func() {
		defer func() { _ = recover() }()
		_ = db.client.WithTx(ctx, func(tx *Tx) error { panic(rename(tx, "Panicked")) })
	}()
	db.unchanged("after a failure and a panic", before)
	db.run("events/update/UPDATE_event.sql", "The row is free again", nil, nil, day(1, 0, 0), day(2, 0, 0), "UTC", resume)
}

// Two transactions that rename the same two clubs in opposite orders. Each changes its
// first club before the other gets to its second, so neither can finish until one is undone.
func TestDeadlock(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	ctx := context.Background()
	var firstClubs sync.WaitGroup
	firstClubs.Add(2)
	var runs atomic.Int32
	rename := func(prefix string, clubs ...int) error {
		started := false
		return db.client.WithTx(ctx, func(tx *Tx) error {
			runs.Add(1)
			for _, club := range clubs {
				if _, err := tx.Exec(ctx, NewQuery("clubs/update/UPDATE_club.sql", fmt.Sprint(prefix, club), club)); err != nil {
					return err
				}
				if !started {
					started = true
					firstClubs.Done()
					firstClubs.Wait()
				}
			}
			return nil
		})
	}
	results := make(chan error, 2)
	go func() { results <- rename("A", gwc, art) }()
	go func() { results <- rename("B", art, gwc) }()
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	equal(t, "times they ran, together", runs.Load(), int32(3))
	// The one that ran again was the last to finish, and none of the other's names are left.
	names := db.rawIDs("SELECT LEFT(name, 1) FROM clubs WHERE id IN (?, ?)", gwc, art)
	if names[0] != names[1] || !strings.Contains("AB", names[0]) {
		t.Errorf("the clubs' names start with %v, want one transaction's", names)
	}
}

func (db *testDB) commit(flow step) {
	db.Helper()
	if err := db.tx(flow); err != nil {
		db.Fatal(err)
	}
}

// data returns every row of every table.
func (db *testDB) data() map[string][]string {
	db.Helper()
	data := map[string][]string{}
	for _, table := range db.rawIDs("SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'") {
		rows, err := db.client.conn.Queryx("SELECT * FROM `" + table + "` ORDER BY 1, 2")
		if table == "topics" || table == "verified_clubs" || table == "admins" {
			rows, err = db.client.conn.Queryx("SELECT * FROM `" + table + "` ORDER BY 1")
		}
		if err != nil {
			db.Fatal(err)
		}
		for rows.Next() {
			row, err := rows.SliceScan()
			if err != nil {
				db.Fatal(err)
			}
			data[table] = append(data[table], fmt.Sprintf("%s", row))
		}
		if err := rows.Err(); err != nil {
			db.Fatal(err)
		}
		rows.Close()
	}
	return data
}

func (db *testDB) unchanged(what string, before map[string][]string) {
	db.Helper()
	after := db.data()
	for table := range before {
		equal(db.T, what+": "+table, after[table], before[table])
	}
}

// allOrNothing stops a flow after its first write, then its second, and so on up to its
// last, and checks that nothing stays behind each time.
func (db *testDB) allOrNothing(writes int, flow step) {
	db.Helper()
	before := db.data()
	injected := errors.New("injected failure")
	for stop := 1; stop <= writes; stop++ {
		done := 0
		err := db.tx(func(tx runner) error {
			exec := tx.exec
			tx.exec = func(query Query) (int64, int64, error) {
				if done == stop {
					return 0, 0, injected
				}
				done++
				return exec(query)
			}
			if err := flow(tx); err != nil {
				return err
			}
			return injected // after the last write, before the commit
		})
		if !errors.Is(err, injected) || done != stop {
			db.Fatalf("stopping after write %d: %d writes, error %v", stop, done, err)
		}
		db.unchanged(fmt.Sprintf("after write %d", stop), before)
	}
}

// inTurn runs two flows at once that start with the same lock. It checks that the second
// waits at the lock while the first holds it, and returns the flows' errors.
func (db *testDB) inTurn(lock Query, first, second step) (firstErr, secondErr error) {
	db.Helper()
	locked, finished := make(chan struct{}), make(chan error, 1)
	started := false
	firstErr = db.tx(func(tx runner) error {
		if err := tx.do(lock); err != nil {
			return err
		}
		started = true
		go func() {
			finished <- db.tx(func(tx runner) error {
				err := tx.do(lock)
				close(locked)
				if err != nil {
					return err
				}
				return second(tx)
			})
		}()
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			select {
			case <-locked:
				return fmt.Errorf("%s doesn't lock: a second transaction got past it", lock.Filepath)
			default:
			}
			var waiting int
			err := db.client.conn.Get(&waiting, `SELECT COUNT(*) FROM performance_schema.data_lock_waits w
				JOIN performance_schema.data_locks l ON l.engine_lock_id = w.requesting_engine_lock_id
				WHERE l.object_schema = DATABASE()`)
			if err != nil {
				return err
			}
			if waiting > 0 {
				return first(tx)
			}
			if time.Now().After(deadline) {
				return errors.New("the second transaction never reached the lock")
			}
		}
	})
	if started {
		secondErr = <-finished
	}
	return firstErr, secondErr
}

func createClub(id *int64, owner, name string, topics ...string) step {
	return func(tx runner) (err error) {
		if _, *id, err = tx.exec(NewQuery("clubs/create/INSERT_club.sql", name)); err != nil {
			return err
		}
		if err := tx.do(
			NewQuery("clubs/create/INSERT_club_info.sql", *id, "https://www.example.com/new", "New."),
			NewQuery("clubs/create/INSERT_club_owner.sql", owner, *id),
		); err != nil {
			return err
		}
		if err := tx.addTopics(*id, topics); err != nil {
			return err
		}
		return tx.record("club", *id, "created")
	}
}

func (r runner) addTopics(club int64, topics []string) error {
	for i, topic := range topics {
		if err := r.do(NewQuery("clubs/tags/replace/INSERT_club_tag.sql", club, i+1, topic)); err != nil {
			return err
		}
	}
	return nil
}

func TestCreateClub(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	var id int64
	before := db.data()
	wantMySQLError(t, db.tx(createClub(&id, li, "MUSIC club", "arts")), errDuplicate, "uq_clubs_name")
	wantMySQLError(t, db.tx(createClub(&id, li, "Chess Club", "career", "chess")), errNoParent, "fk_club_tags_topic")
	wantMySQLError(t, db.tx(createClub(&id, li, "Chess Club", "career", "arts", "sports", "community")), errCheck, "chk_club_tags_slot")
	db.unchanged("refused clubs", before)
	db.allOrNothing(6, createClub(&id, li, "Chess Club", "career", "arts"))

	db.commit(createClub(&id, li, "Chess Club", "career", "arts"))
	equal(t, "the club", db.club(int(id)), clubRow{
		ID: int(id), Name: "Chess Club", WebsiteURL: ptr("https://www.example.com/new"), Description: ptr("New."),
		Tags: tags{"career", "arts"}, MemberCount: 1,
	})
	equal(t, "its members", db.roles(int(id)), map[string]string{li: "owner"})
}

func TestUpdateClub(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	// A PATCH with a name and topics, but no website or description.
	patch := func(name string, topics ...string) step {
		return func(tx runner) error {
			var club clubRow
			if err := tx.get(&club, NewQuery("clubs/get/SELECT_club.sql", gwc)); err != nil {
				return err
			}
			if err := tx.do(
				NewQuery("clubs/update/UPDATE_club.sql", name, gwc),
				NewQuery("clubs/update/UPSERT_club_info.sql", gwc, club.WebsiteURL, club.Description),
				NewQuery("clubs/tags/replace/DELETE_club_tags.sql", gwc),
			); err != nil {
				return err
			}
			if err := tx.addTopics(gwc, topics); err != nil {
				return err
			}
			return tx.record("club", gwc, "updated")
		}
	}
	before := db.data()
	wantMySQLError(t, db.tx(patch("GWC", "career", "nonsense")), errNoParent, "fk_club_tags_topic")
	wantMySQLError(t, db.tx(patch("Art Club", "career")), errDuplicate, "uq_clubs_name")
	db.unchanged("refused updates", before)
	db.allOrNothing(6, patch("GWC", "career", "technology"))

	db.commit(patch("GWC", "career", "technology"))
	want := gwcRow()
	want.Name, want.Tags = "GWC", tags{"career", "technology"}
	equal(t, "the club", db.club(gwc), want)
}

func TestCreateEvent(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	var id int64
	create := func(coHosts ...int) step {
		return func(tx runner) (err error) {
			if _, id, err = tx.exec(NewQuery("events/create/INSERT_event.sql", kelly, "Study Hall", "Room 1", nil, "draft", day(3, 18, 0), day(3, 19, 0), "America/New_York")); err != nil {
				return err
			}
			if err := tx.do(
				NewQuery("events/create/INSERT_event_description.sql", id, "Bring a book."),
				NewQuery("events/create/INSERT_event_club_link.sql", id, gwc, true),
			); err != nil {
				return err
			}
			for _, club := range coHosts {
				if err := tx.do(NewQuery("events/create/INSERT_event_club_link.sql", id, club, false)); err != nil {
					return err
				}
			}
			return tx.record("event", id, "created")
		}
	}
	before := db.data()
	wantMySQLError(t, db.tx(create(hunterCS, noClub)), errNoParent, "fk_events_to_clubs_club")
	db.unchanged("an unknown co-host", before)
	db.allOrNothing(6, create(hunterCS, math))

	db.commit(create(hunterCS, math))
	equal(t, "the event", db.event(int(id)), eventRow{
		ID: int(id), AuthorID: ptr(kelly), Title: "Study Hall", Location: ptr("Room 1"), Status: "draft",
		StartDate: day(3, 18, 0), EndDate: day(3, 19, 0), Timezone: "America/New_York", CreatedAt: loadTime, UpdatedAt: loadTime,
		Description: ptr("Bring a book."), OwnerClubID: ptr(gwc), OwnerClubName: ptr("Girls Who Code @ Hunter"), OwnerLogoObjectKey: ptr(objectKeys[gwcLogo]),
		Associates: associates{{hunterCS, "Hunter CS Club", ptr(objectKeys[csLogo])}, {math, "Math Club", nil}},
	})
}

// eventPatch is a PATCH body. A nil field was left out.
type eventPatch struct {
	title, location, description *string
	associates                   []int
	status                       string
}

func patchEvent(id int, patch eventPatch) step {
	return func(tx runner) error {
		var event eventForUpdate
		if err := tx.get(&event, NewQuery("events/update/SELECT_event_for_update.sql", id)); err != nil {
			return err
		}
		if patch.title != nil {
			event.Title = *patch.title
		}
		if patch.location != nil {
			event.Location = patch.location
		}
		if err := tx.do(NewQuery("events/update/UPDATE_event.sql", event.Title, event.Location, event.RSVPLink,
			event.StartDate, event.EndDate, event.Timezone, id)); err != nil {
			return err
		}
		if patch.description != nil {
			if err := tx.do(NewQuery("events/update/UPSERT_event_description.sql", id, *patch.description)); err != nil {
				return err
			}
		}
		if patch.associates != nil {
			if err := tx.do(NewQuery("events/update/DELETE_event_associates.sql", id)); err != nil {
				return err
			}
			for _, club := range patch.associates {
				if err := tx.do(NewQuery("events/create/INSERT_event_club_link.sql", id, club, false)); err != nil {
					return err
				}
			}
		}
		action := "updated"
		if patch.status != "" && patch.status != event.Status {
			action = patch.status
			if err := tx.must("events/update/UPDATE_event_status_"+patch.status+".sql", id); err != nil {
				return err
			}
		}
		return tx.record("event", id, action)
	}
}

func TestUpdateEvent(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	full := eventPatch{ptr("Alumni Panel"), ptr("Room 9"), ptr("New."), []int{hunterCS, math}, "posted"}

	before := db.data()
	for what, test := range map[string]struct {
		event int
		patch eventPatch
	}{
		"posting a draft with no location": {gameNight, eventPatch{title: ptr("x"), description: ptr("x"), associates: []int{math}, status: "posted"}},
		"cancelling a draft":               {speakers, eventPatch{title: ptr("x"), associates: []int{math}, status: "cancelled"}},
	} {
		if err := db.tx(patchEvent(test.event, test.patch)); !errors.Is(err, errRefused) {
			t.Errorf("%s: %v", what, err)
		}
		db.unchanged(what, before)
	}
	wantMySQLError(t, db.tx(patchEvent(hackathon, eventPatch{title: ptr("x"), associates: []int{art, noClub}})), errNoParent, "fk_events_to_clubs_club")
	db.unchanged("an unknown co-host", before)
	db.allOrNothing(7, patchEvent(speakers, full))

	want := db.event(speakers)
	db.commit(patchEvent(speakers, full))
	want.Title, want.Location, want.Description, want.Status, want.UpdatedAt = "Alumni Panel", ptr("Room 9"), ptr("New."), "posted", loadTime
	want.Associates = associates{{hunterCS, "Hunter CS Club", ptr(objectKeys[csLogo])}, {math, "Math Club", nil}}
	equal(t, "every field", db.event(speakers), want)

	// A location sent with the status counts, because the fields are written first.
	db.commit(patchEvent(gameNight, eventPatch{location: ptr("Room 3"), status: "posted"}))
	equal(t, "Game Night's status", db.status("events", gameNight), "posted")
	// The status it already has isn't a change.
	db.commit(patchEvent(resume, eventPatch{title: ptr("CV Workshop"), status: "posted"}))
	equal(t, "the workshop's title", db.event(resume).Title, "CV Workshop")

	db.commit(patchEvent(resume, eventPatch{status: "cancelled"}))
	db.commit(patchEvent(resume, eventPatch{status: "posted"}))
	equal(t, "cancelled, then posted again", db.status("events", resume), "posted")
}

func TestUpdateEventInTurn(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	var seen eventForUpdate
	first, second := db.inTurn(NewQuery("events/update/SELECT_event_for_update.sql", hackathon),
		patchEvent(hackathon, eventPatch{title: ptr("Hackathon"), description: ptr("New."), associates: []int{math}}),
		func(tx runner) error {
			if err := tx.get(&seen, NewQuery("events/update/SELECT_event_for_update.sql", hackathon)); err != nil {
				return err
			}
			return patchEvent(hackathon, eventPatch{location: ptr("Gym")})(tx)
		})
	if err := errors.Join(first, second); err != nil {
		t.Fatal(err)
	}
	equal(t, "what the second update merged into", []*string{&seen.Title, seen.Description}, []*string{ptr("Hackathon"), ptr("New.")})
	equal(t, "the co-hosts it saw", seen.Associates, clubIDs{math})
	want := hackathonRow()
	want.Associates = associates{{math, "Math Club", nil}}
	want.Title, want.Description, want.Location, want.UpdatedAt = "Hackathon", ptr("New."), ptr("Gym"), loadTime
	equal(t, "both updates", db.event(hackathon), want)
}

func TestDeleteAndRestoreEvent(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	const id = hackathon
	equal(t, "delete", db.run("events/delete/UPDATE_event_soft_delete.sql", id), int64(1))
	for what, ids := range map[string][]int{
		"GET /events":                  db.eventIDs("events/read/SELECT_events.sql", false, nil, day(12, 0, 0), nil, 50, 0),
		"GET /events/{eventId}":        db.eventIDs("events/read/SELECT_event.sql", id, true),
		"GET /auth/events/{eventId}":   db.eventIDs("events/read/SELECT_event.sql", id, false),
		"GET /clubs/{clubId}/events":   db.eventIDs("clubs/events/list/SELECT_club_events.sql", hunterCS, nil, day(12, 0, 0), nil, 50, 0),
		"GET /me/events for an owner":  db.eventIDs("me/events/list/SELECT_student_events.sql", shohruz, nil, day(12, 0, 0), nil, 50, 0),
		"GET /me/events for a co-host": db.eventIDs("me/events/list/SELECT_student_events.sql", ethan, nil, day(12, 0, 0), nil, 50, 0),
	} {
		equal(t, what+" after the delete", ids, []int{})
	}

	// Managers of the owning club and admins may restore, but not a co-host's managers.
	for student, want := range map[string][2]string{shohruz: {"1", "0"}, fatima: {"0", "1"}, ethan: {"0", "0"}, li: {"0", "0"}} {
		equal(t, "who may restore: "+student, [2]string{
			db.value("authorization/events/manages_owner_club/IS_student_owner_club_manager.sql", student, id),
			db.value("authorization/admins/is_admin/IS_admin.sql", student),
		}, want)
	}
	last := loadTime.Add(30*days - time.Second)
	equal(t, "restore", db.at(last).run("events/restore/UPDATE_event_restore.sql", id), int64(1))
	want := hackathonRow()
	want.UpdatedAt = last
	equal(t, "the event as it was", db.event(id), want)
}

// replacement is a logo or flyer confirm: it stores a file, points at it, and releases
// the file it replaces.
type replacement struct {
	lock, point string // the statements that lock the club or event, and point it at the file
	target      int
	purpose     string
}

func (r replacement) with(image, objectKey string) step {
	return func(tx runner) error {
		var old *string
		if r.purpose == "event-thumbnail" {
			var event eventForUpdate
			if err := tx.get(&event, NewQuery(r.lock, r.target)); err != nil {
				return err
			}
			old = event.ThumbnailID
		} else {
			var club clubLogo
			if err := tx.get(&club, NewQuery(r.lock, r.target)); err != nil {
				return err
			}
			old = club.LogoID
		}
		if err := tx.do(NewQuery("images/create/INSERT_image.sql", image, gwc, kelly, r.purpose, objectKey, nil, "image/png", "New")); err != nil {
			return err
		}
		if err := tx.must(r.point, image, r.target); err != nil {
			return err
		}
		if old != nil {
			if err := tx.do(NewQuery("images/release/UPDATE_image_soft_delete_if_unused.sql", *old)); err != nil {
				return err
			}
		}
		if r.purpose == "event-thumbnail" {
			return tx.record("event", r.target, "updated")
		}
		return tx.record("club", r.target, "updated")
	}
}

func flyerOf(event int) replacement {
	return replacement{"events/update/SELECT_event_for_update.sql", "events/thumbnails/confirm/UPDATE_event_thumbnail.sql", event, "event-thumbnail"}
}

func logoOf(club int) replacement {
	return replacement{"clubs/thumbnails/confirm/SELECT_club_logo_for_update.sql", "clubs/thumbnails/confirm/UPDATE_club_logo.sql", club, "club-thumbnail"}
}

func TestReplaceFlyerAndLogo(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		replace  replacement
		old      string
		share    string // another use of the old file
		released bool
	}{
		{"a flyer nothing else uses", flyerOf(hackathon), hackathonFlyer, "", true},
		{"a flyer that's also in its gallery", flyerOf(kickoff), kickoffFlyer, "", false},
		{"a flyer another event uses", flyerOf(hackathon), hackathonFlyer, "UPDATE events SET fk_thumbnail_id = ? WHERE id = 2", false},
		{"a flyer a restorable event uses", flyerOf(hackathon), hackathonFlyer, "UPDATE events SET fk_thumbnail_id = ? WHERE id = 9", false},
		{"a logo nothing else uses", logoOf(gwc), gwcLogo, "", true},
		{"a logo another club uses", logoOf(gwc), gwcLogo, "UPDATE clubs SET fk_logo_id = ? WHERE id = 1", false},
		{"a logo in a gallery", logoOf(gwc), gwcLogo, "INSERT INTO event_images (fk_image_id, fk_event_id) VALUES (?, 2)", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			db := newDB(t)
			if test.share != "" {
				db.raw(test.share, test.old)
			}
			before := db.data()
			wantMySQLError(t, db.tx(test.replace.with(newImage, objectKeys[csLogo])), errDuplicate, "uq_images_object_key")
			db.unchanged("a file stored already", before)
			db.allOrNothing(4, test.replace.with(newImage, "new.png"))

			uses := db.uses(test.old)
			db.commit(test.replace.with(newImage, "new.png"))
			equal(t, "the old file is deleted", db.deletedAt(test.old) != nil, test.released)
			equal(t, "the new file is deleted", db.deletedAt(newImage) != nil, false)
			if test.replace.purpose == "club-thumbnail" {
				uses[0]--
				equal(t, "the new file's uses", db.uses(newImage), [3]int{1, 0, 0})
			} else {
				uses[1]--
				equal(t, "the new file's uses", db.uses(newImage), [3]int{0, 1, 0})
			}
			equal(t, "the old file's other uses", db.uses(test.old), uses)
		})
	}
	t.Run("a first logo", func(t *testing.T) {
		t.Parallel()
		db := newDB(t)
		db.commit(logoOf(cooking).with(newImage, "new.png"))
		equal(t, "the logo", db.club(cooking).ThumbnailURL, ptr("new.png"))
		equal(t, "images deleted", db.count("images WHERE deleted_at IS NOT NULL"), 2)
	})
}

func TestReplaceFlyerAndLogoInTurn(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		replace replacement
		old     string
	}{"flyer": {flyerOf(hackathon), hackathonFlyer}, "logo": {logoOf(gwc), gwcLogo}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := newDB(t)
			first, second := db.inTurn(NewQuery(test.replace.lock, test.replace.target),
				test.replace.with(newImage, "first.png"), test.replace.with(noImage, "second.png"))
			if err := errors.Join(first, second); err != nil {
				t.Fatal(err)
			}
			// The second confirm released the first one's file, not the original twice.
			equal(t, "deleted: original, first, second",
				[]bool{db.deletedAt(test.old) != nil, db.deletedAt(newImage) != nil, db.deletedAt(noImage) != nil},
				[]bool{true, true, false})
		})
	}
}

func TestAddGalleryImage(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	add := func(event int, image string) step {
		return func(tx runner) error {
			var row eventForUpdate
			if err := tx.get(&row, NewQuery("events/update/SELECT_event_for_update.sql", event)); err != nil {
				return err
			}
			return tx.do(
				NewQuery("images/create/INSERT_image.sql", newImage, row.OwnerClubID, kelly, "event-image", "new.png", nil, "image/png", nil),
				NewQuery("events/images/confirm/INSERT_event_image.sql", event, image),
			)
		}
	}
	before := db.data()
	wantMySQLError(t, db.tx(add(resume, noImage)), errNoParent, "fk_event_images_image")
	db.unchanged("a failed link", before)
	db.allOrNothing(2, add(resume, newImage))
	db.commit(add(resume, newImage))
	equal(t, "the gallery", db.gallery(resume), []galleryRow{{newImage, "image/png", "new.png", nil}})
	equal(t, "the owning club", db.count("images WHERE id = ? AND fk_club_id = ?", newImage, gwc), 1)
}

func takedown(image string) []Query {
	return []Query{
		NewQuery("images/delete/UPDATE_clubs_clear_logo.sql", image),
		NewQuery("images/delete/UPDATE_events_clear_thumbnail.sql", image),
		NewQuery("images/delete/DELETE_event_image_links.sql", image),
		NewQuery("images/delete/UPDATE_image_soft_delete.sql", image),
	}
}

func TestTakeDownImage(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	// The group photo is in two galleries. Use it as a logo and a flyer as well.
	db.raw("UPDATE clubs SET fk_logo_id = ? WHERE id = ?", groupPhoto, art)
	db.raw("UPDATE events SET fk_thumbnail_id = ? WHERE id = ?", groupPhoto, resume)
	db.allOrNothing(4, func(tx runner) error { return tx.do(takedown(groupPhoto)...) })

	results, err := db.client.ExecMulti(context.Background(), takedown(groupPhoto))
	if err != nil {
		t.Fatal(err)
	}
	affected := []int64{}
	for _, result := range results {
		n, err := result.RowsAffected()
		if err != nil {
			t.Fatal(err)
		}
		affected = append(affected, n)
	}
	equal(t, "affected rows", affected, []int64{1, 1, 2, 1})
	equal(t, "uses left", db.uses(groupPhoto), [3]int{})
	db.noRow("images/get/SELECT_image.sql", groupPhoto)
	equal(t, "purgeable at 30 days", db.at(loadTime.Add(30*days)).purgeable(10), []string{oldLogo, oldHackathonPic})
	equal(t, "purgeable past 30 days", db.at(loadTime.Add(30*days+time.Second)).purgeable(10), []string{oldLogo, oldHackathonPic, groupPhoto})
}

func TestOwnersInTurn(t *testing.T) {
	t.Parallel()
	const lock = "clubs/members/update_role/SELECT_club_owners_for_update.sql"
	const role, leave = "clubs/members/update_role/UPDATE_club_member_role.sql", "clubs/members/leave/DELETE_club_member.sql"
	for name, test := range map[string]struct {
		first, second Query
		roles         map[string]string
	}{
		"both owners demote each other": {
			NewQuery(role, hunterCS, david, "member"), NewQuery(role, hunterCS, shohruz, "member"),
			map[string]string{shohruz: "owner", david: "member", li: "member"},
		},
		"both owners leave": {
			NewQuery(leave, shohruz, hunterCS), NewQuery(leave, david, hunterCS),
			map[string]string{david: "owner", li: "member"},
		},
		"one leaves while being the only one left": {
			NewQuery(role, hunterCS, david, "eboard"), NewQuery(leave, shohruz, hunterCS),
			map[string]string{shohruz: "owner", david: "eboard", li: "member"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := newDB(t)
			first, second := db.inTurn(NewQuery(lock, hunterCS),
				func(tx runner) error { return tx.must(test.first.Filepath, test.first.Args...) },
				func(tx runner) error { return tx.must(test.second.Filepath, test.second.Args...) })
			if first != nil || !errors.Is(second, errRefused) {
				t.Errorf("first: %v, second: %v, want only the second refused", first, second)
			}
			equal(t, "Hunter CS's members", db.roles(hunterCS), test.roles)
		})
	}
}

// TestClubsDontDeadlock changes two clubs at once, each with its own owners locked.
func TestClubsDontDeadlock(t *testing.T) {
	t.Parallel()
	const role, leave = "clubs/members/update_role/UPDATE_club_member_role.sql", "clubs/members/leave/DELETE_club_member.sql"
	for name, queries := range map[string]map[int]Query{
		"role changes": {gwc: NewQuery(role, gwc, anthony, "member"), cooking: NewQuery(role, cooking, james, "member")},
		"leaving":      {gwc: NewQuery(leave, anthony, gwc), cooking: NewQuery(leave, james, cooking)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := newDB(t)
			var bothLocked sync.WaitGroup
			bothLocked.Add(len(queries))
			results := make(chan error, len(queries))
			for club, query := range queries {
				go func() {
					results <- db.tx(func(tx runner) error {
						err := tx.do(NewQuery("clubs/members/update_role/SELECT_club_owners_for_update.sql", club))
						bothLocked.Done()
						if err != nil {
							return err
						}
						bothLocked.Wait()
						return tx.must(query.Filepath, query.Args...)
					})
				}()
			}
			for range queries {
				if err := <-results; err != nil {
					t.Error(err)
				}
			}
		})
	}
}

func TestAdminsInTurn(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	remove := func(admin string) step {
		return func(tx runner) error { return tx.must("admins/delete/DELETE_admin.sql", admin) }
	}
	first, second := db.inTurn(NewQuery("admins/delete/SELECT_admins_for_update.sql"), remove(kyle), remove(fatima))
	if first != nil || !errors.Is(second, errRefused) {
		t.Errorf("first: %v, second: %v, want only the second refused", first, second)
	}
	equal(t, "admins", db.rawIDs("SELECT fk_student_id FROM admins"), []string{fatima})
}

func TestCreateAnnouncement(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	create := func(coOwners ...int) (int64, error) {
		batch := []Query{
			NewQuery("announcements/create/INSERT_announcement.sql", kelly, "News", "Hello.", "posted"),
			NewQuery("announcements/create/INSERT_announcement_club_link.sql", gwc, true),
		}
		needID := []bool{true}
		for _, club := range coOwners {
			batch, needID = append(batch, NewQuery("announcements/create/INSERT_announcement_club_link.sql", club, false)), append(needID, true)
		}
		return db.client.ExecInsertQuery(context.Background(), batch, needID)
	}
	before := db.data()
	_, err := create(math, noClub)
	wantMySQLError(t, err, errNoParent, "fk_announcements_to_clubs_club")
	db.unchanged("an unknown co-owner", before)

	id, err := create(math)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "its co-owners", db.announcement(int(id)).Associates, associates{{math, "Math Club", nil}})
	equal(t, "GWC's list, with the new one first", db.announcementIDs("clubs/announcements/list/SELECT_club_announcements.sql", gwc, 50, 0),
		[]int{int(id), welcome, roomChange, registration})
}

func TestUpdateAnnouncement(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	// A PATCH that leaves out a nil title or body.
	patch := func(id int, title, body *string, coOwners []int, post bool) step {
		return func(tx runner) error {
			var row struct {
				ID          int     `db:"id"`
				Title       string  `db:"title"`
				Body        *string `db:"body"`
				Status      string  `db:"status"`
				OwnerClubID *int    `db:"owner_club_id"`
			}
			if err := tx.get(&row, NewQuery("announcements/update/SELECT_announcement_for_update.sql", id)); err != nil {
				return err
			}
			if title != nil {
				row.Title = *title
			}
			if body != nil {
				row.Body = body
			}
			if err := tx.do(
				NewQuery("announcements/update/UPDATE_announcement.sql", row.Title, row.Body, id),
				NewQuery("announcements/update/DELETE_announcement_associates.sql", id),
			); err != nil {
				return err
			}
			for _, club := range coOwners {
				if err := tx.do(NewQuery("announcements/create/INSERT_announcement_club_link.sql", id, club, false)); err != nil {
					return err
				}
			}
			if post && row.Status == "draft" {
				return tx.must("announcements/update/UPDATE_announcement_status_posted.sql", id)
			}
			return nil
		}
	}
	before := db.data()
	if err := db.tx(patch(mentorship, ptr("x"), nil, []int{math}, true)); !errors.Is(err, errRefused) {
		t.Errorf("posting a draft with no body: %v", err)
	}
	db.unchanged("posting a draft with no body", before)
	wantMySQLError(t, db.tx(patch(registration, ptr("x"), nil, []int{math, noClub}, false)), errNoParent, "fk_announcements_to_clubs_club")
	db.unchanged("an unknown co-owner", before)
	db.allOrNothing(4, patch(mentorship, nil, ptr("Sign up."), []int{math}, true))

	want := db.announcement(mentorship)
	db.commit(patch(mentorship, nil, ptr("Sign up."), []int{math}, true))
	want.Body, want.Status, want.PostedAt, want.UpdatedAt = ptr("Sign up."), "posted", &loadTime, loadTime
	want.Associates = associates{{math, "Math Club", nil}}
	equal(t, "the posted announcement", db.announcement(mentorship), want)

	first, second := db.inTurn(NewQuery("announcements/update/SELECT_announcement_for_update.sql", roomChange),
		patch(roomChange, ptr("Room 9"), nil, nil, false), patch(roomChange, nil, ptr("Today only."), nil, false))
	if err := errors.Join(first, second); err != nil {
		t.Fatal(err)
	}
	got := db.announcement(roomChange)
	equal(t, "both updates", []string{got.Title, *got.Body}, []string{"Room 9", "Today only."})
}

func TestPurge(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	// The auditions event's photo is also in demo day's gallery, so it has to stay.
	db.raw("INSERT INTO event_images (fk_event_id, fk_image_id) VALUES (?, ?)", demoDay, stagePhoto)
	// A purged announcement has to take its notifications with it.
	db.raw("INSERT INTO notifications (id, fk_recipient_id, type, fk_announcement_id) VALUES (20, ?, 'announcement.posted', ?)", li, auditionsNews)
	records := []Query{
		NewQuery("events/purge/UPDATE_images_of_purgeable_events.sql"),
		NewQuery("events/purge/DELETE_purgeable_events.sql"),
		NewQuery("announcements/purge/DELETE_purgeable_announcements.sql"),
	}
	// purge returns the ids of the files whose S3 objects the API would then delete.
	purge := func(db *testDB) []string {
		t.Helper()
		if _, err := db.client.ExecMulti(context.Background(), records); err != nil {
			t.Fatal(err)
		}
		files := []string{}
		for range 20 {
			batch := db.purgeable(1)
			if len(batch) == 0 {
				return files
			}
			equal(t, "rows deleted for "+batch[0], db.run("images/purge/DELETE_purged_image.sql", batch[0]), int64(1))
			files = append(files, batch[0])
		}
		t.Fatal("the image batches never came back empty")
		return nil
	}
	db.allOrNothing(3, func(tx runner) error { return tx.do(records...) })

	equal(t, "files purged, oldest first", purge(db), []string{auditionsFlyer, oldLogo})
	equal(t, "events", db.rawIDs("SELECT id FROM events ORDER BY id"), []string{"1", "2", "3", "4", "5", "6", "7", "9", "10", "11"})
	equal(t, "announcements", db.rawIDs("SELECT id FROM announcements ORDER BY id"), []string{"1", "2", "3", "4", "5"})
	equal(t, "notifications", db.count("notifications"), 14) // the seed's own
	equal(t, "demo day's gallery", len(db.gallery(demoDay)), 2)
	after := db.data()
	equal(t, "files purged the second time", purge(db), []string{})
	db.unchanged("a second purge", after)

	// Right up to the last second, what a purge leaves can still be restored.
	last := db.at(loadTime.Add(25*days - time.Second))
	equal(t, "files purged 25 days on", purge(last), []string{})
	equal(t, "restore the event", last.run("events/restore/UPDATE_event_restore.sql", musicNight), int64(1))
	equal(t, "restore the announcement", last.run("announcements/restore/UPDATE_announcement_restore.sql", hoursCancelled), int64(1))
}

func TestJoinLeaveAndRoles(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	const lock = "clubs/members/update_role/SELECT_club_owners_for_update.sql"
	change := func(path string, args ...any) step {
		return func(tx runner) error {
			if err := tx.do(NewQuery(lock, art)); err != nil {
				return err
			}
			return tx.must(path, args...)
		}
	}
	setRole := func(student, role string) error {
		return db.tx(change("clubs/members/update_role/UPDATE_club_member_role.sql", art, student, role))
	}
	leave := func(student string) error {
		return db.tx(change("clubs/members/leave/DELETE_club_member.sql", student, art))
	}
	refused := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, errRefused) {
			t.Errorf("%s: %v, want it refused", what, err)
		}
	}
	allowed := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	refused("the last owner leaves", leave(olivia))
	equal(t, "li joins", db.run("clubs/members/create/INSERT_club_member.sql", art, li), int64(1))
	refused("the last owner still can't leave", leave(olivia))
	refused("the last owner steps down", setRole(olivia, "member"))
	allowed("li becomes an owner", setRole(li, "owner"))
	allowed("the first owner leaves", leave(olivia))
	refused("the new last owner steps down", setRole(li, "eboard"))
	equal(t, "Art's members", db.roles(art), map[string]string{li: "owner"})
}

// Joining a club mustn't wait for someone else who is joining. When each could wait for
// the other, students who joined at the same moment got a deadlock error.
func TestJoinsDontWaitForEachOther(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	const join = "clubs/members/create/INSERT_club_member.sql"
	const first, second = "abababab-0000-0000-0000-000000000001", "abababab-0000-0000-0000-000000000002"
	for _, student := range []string{first, second} {
		db.run("students/ensure/UPSERT_student_sub_only.sql", student)
	}
	db.commit(func(tx runner) error {
		if err := tx.must(join, art, first); err != nil {
			return err
		}
		// The first student's row is written but not committed.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := db.client.Exec(ctx, NewQuery(join, art, second))
		return err
	})
	equal(t, "Art's members", db.roles(art), map[string]string{olivia: "owner", first: "member", second: "member"})
}
