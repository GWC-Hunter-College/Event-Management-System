package client

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"
)

// The seed's rows, by the names the tests use. Expected values come from
// migrations/seed/2026_09_29_baseline_seed.sql and the documented rules.
const (
	kelly   = "11111111-1111-1111-1111-111111111111" // owner of GWC, member of Cooking
	kyle    = "22222222-2222-2222-2222-222222222222" // admin, e-board of GWC
	shohruz = "33333333-3333-3333-3333-333333333333" // one of Hunter CS's two owners
	anthony = "44444444-4444-4444-4444-444444444444" // e-board of GWC, member of Cooking
	maria   = "55555555-5555-5555-5555-555555555555" // owner of Cooking
	james   = "66666666-6666-6666-6666-666666666666" // e-board of Cooking
	sophia  = "77777777-7777-7777-7777-777777777777" // member of GWC
	li      = "88888888-8888-8888-8888-888888888888" // member of GWC and Hunter CS
	david   = "99999999-9999-9999-9999-999999999999" // Hunter CS's other owner
	fatima  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" // admin, owner of Hiking, member of Math
	aaron   = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb" // owner of Math
	nina    = "cccccccc-cccc-cccc-cccc-cccccccccccc" // owner of Drama
	ethan   = "dddddddd-dddd-dddd-dddd-dddddddddddd" // owner of Robotics
	olivia  = "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee" // owner of Art
	ryan    = "ffffffff-ffff-ffff-ffff-ffffffffffff" // owner of Music
	noEmail = "12121212-1212-1212-1212-121212121212" // member of GWC with a NULL email
	nobody  = "00000000-0000-0000-0000-000000000000" // not a student

	cooking, gwc, hunterCS, math, drama, robotics, art, music, hiking = 1, 2, 3, 4, 5, 6, 7, 8, 9
	noClub                                                            = 999

	kickoff     = 1  // GWC, 20 days ago
	resume      = 2  // GWC with Hunter CS, in 5 days
	hackathon   = 3  // Hunter CS with Math and Robotics, in 12 days
	festival    = 4  // Cooking with Drama and Art, in 9 days, cancelled
	gameNight   = 5  // GWC draft with no location
	speakers    = 6  // GWC draft
	orientation = 7  // Math, 40 days ago
	auditions   = 8  // Drama, deleted 45 days ago
	musicNight  = 9  // Music, deleted 3 days ago
	demoDay     = 10 // Robotics, 2 days ago
	officeHours = 11 // Hunter CS, going on now
	noEvent     = 999

	registration   = 1 // Hunter CS with GWC and Robotics, posted 2 days ago
	roomChange     = 2 // GWC, posted a day ago
	mentorship     = 3 // GWC draft with no body
	hoursCancelled = 4 // Hunter CS, deleted 5 days ago
	welcome        = 5 // GWC, drafted 25 days ago, posted 12 hours ago
	auditionsNews  = 6 // Drama, deleted 40 days ago
	noAnnouncement = 999

	imageID         = "a0000000-0000-0000-0000-00000000000"
	gwcLogo         = imageID + "1"
	csLogo          = imageID + "2"
	kickoffFlyer    = imageID + "3" // also in the kickoff's gallery
	roomPhoto       = imageID + "4"
	groupPhoto      = imageID + "5" // in the kickoff's and demo day's galleries
	hackathonFlyer  = imageID + "6"
	auditionsFlyer  = imageID + "7"
	stagePhoto      = imageID + "8" // used only by the auditions event
	oldLogo         = imageID + "9" // deleted 40 days ago
	oldHackathonPic = imageID + "a" // deleted 2 days ago
	noImage         = "00000000-0000-0000-0000-00000000000f"
)

var objectKeys = map[string]string{
	gwcLogo:         "clubs/2/thumbnails/" + gwcLogo + ".png",
	csLogo:          "clubs/3/thumbnails/" + csLogo + ".png",
	kickoffFlyer:    "events/1/thumbnails/" + kickoffFlyer + ".jpg",
	roomPhoto:       "events/1/images/" + roomPhoto + ".jpg",
	groupPhoto:      "events/1/images/" + groupPhoto + ".jpg",
	hackathonFlyer:  "events/3/thumbnails/" + hackathonFlyer + ".png",
	auditionsFlyer:  "events/8/thumbnails/" + auditionsFlyer + ".png",
	stagePhoto:      "events/8/images/" + stagePhoto + ".jpg",
	oldLogo:         "clubs/2/thumbnails/" + oldLogo + ".png",
	oldHackathonPic: "events/3/thumbnails/" + oldHackathonPic + ".png",
}

var (
	allStudents = []string{kelly, kyle, shohruz, anthony, maria, james, sophia, li, david, fatima, aaron, nina, ethan, olivia, ryan, noEmail}
	allClubs    = []int{cooking, gwc, hunterCS, math, drama, robotics, art, music, hiking}
	allEvents   = []int{kickoff, resume, hackathon, festival, gameNight, speakers, orientation, auditions, musicNight, demoDay, officeHours}

	hour = time.Hour
	days = 24 * time.Hour
)

// Rows as the queries return them. sqlx fails on a column with no field, so these
// also pin each query's documented columns.
type eventRow struct {
	ID                 int        `db:"id"`
	AuthorID           *string    `db:"fk_author_id"`
	ThumbnailID        *string    `db:"fk_thumbnail_id"`
	ThumbnailObjectKey *string    `db:"thumbnail_object_key"`
	AltText            *string    `db:"alt_text"`
	Title              string     `db:"title"`
	Location           *string    `db:"location"`
	RSVPLink           *string    `db:"rsvp_link"`
	Status             string     `db:"status"`
	StartDate          time.Time  `db:"start_date"`
	EndDate            time.Time  `db:"end_date"`
	Timezone           string     `db:"timezone"`
	CreatedAt          time.Time  `db:"created_at"`
	UpdatedAt          time.Time  `db:"updated_at"`
	Description        *string    `db:"description"`
	ImageCount         int        `db:"image_count"`
	OwnerClubID        *int       `db:"owner_club_id"`
	OwnerClubName      *string    `db:"owner_club_name"`
	OwnerLogoObjectKey *string    `db:"owner_logo_object_key"`
	Associates         associates `db:"associates"`
}

type announcementRow struct {
	ID                 int        `db:"id"`
	AuthorID           *string    `db:"fk_author_id"`
	Title              string     `db:"title"`
	Body               *string    `db:"body"`
	Status             string     `db:"status"`
	PostedAt           *time.Time `db:"posted_at"`
	CreatedAt          time.Time  `db:"created_at"`
	UpdatedAt          time.Time  `db:"updated_at"`
	OwnerClubID        *int       `db:"owner_club_id"`
	OwnerClubName      *string    `db:"owner_club_name"`
	OwnerLogoObjectKey *string    `db:"owner_logo_object_key"`
	Associates         associates `db:"associates"`
}

type clubRow struct {
	ID           int     `db:"id"`
	Name         string  `db:"name"`
	ThumbnailURL *string `db:"thumbnail_url"`
	WebsiteURL   *string `db:"website_url"`
	Description  *string `db:"description"`
	Tags         tags    `db:"tags"`
	MemberCount  int     `db:"member_count"`
	Verified     bool    `db:"verified"`
}

type personRow struct {
	StudentID string  `db:"student_id"`
	Email     *string `db:"email"`
	FirstName *string `db:"first_name"`
	LastName  *string `db:"last_name"`
	Role      string  `db:"role"`
}

type associate struct {
	ID            int     `json:"id"`
	Name          string  `json:"name"`
	LogoObjectKey *string `json:"logoObjectKey"`
}

// associates come in no guaranteed order, so scanning sorts them by id, as the API does.
type associates []associate

func (a *associates) Scan(source any) error {
	*a = nil
	if err := scanJSON(source, a); err != nil {
		return err
	}
	slices.SortFunc(*a, func(x, y associate) int { return x.ID - y.ID })
	return nil
}

// clubIDs come in no guaranteed order either.
type clubIDs []int

func (ids *clubIDs) Scan(source any) error {
	*ids = nil
	if err := scanJSON(source, ids); err != nil {
		return err
	}
	slices.Sort(*ids)
	return nil
}

type tags []string

func (t *tags) Scan(source any) error { *t = nil; return scanJSON(source, t) }

func scanJSON(source, dest any) error {
	content, ok := source.([]byte)
	if !ok {
		return fmt.Errorf("a JSON column holds %T", source)
	}
	return json.Unmarshal(content, dest)
}

func (db *testDB) events(path string, args ...any) []eventRow {
	db.Helper()
	var rows []eventRow
	if err := db.choose(&rows, NewQuery(path, args...)); err != nil {
		db.Fatalf("%s: %v", path, err)
	}
	return rows
}

func (db *testDB) eventIDs(path string, args ...any) []int {
	db.Helper()
	ids := []int{}
	for _, row := range db.events(path, args...) {
		ids = append(ids, row.ID)
	}
	return ids
}

func (db *testDB) announcementIDs(path string, args ...any) []int {
	db.Helper()
	var rows []announcementRow
	if err := db.choose(&rows, NewQuery(path, args...)); err != nil {
		db.Fatalf("%s: %v", path, err)
	}
	ids := []int{}
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

// deletedAgo matches rows deleted that many days ago, to within the time a real clock
// moves while a test runs.
func deletedAgo(days int) string {
	return fmt.Sprintf("ABS(TIMESTAMPDIFF(SECOND, deleted_at, CURRENT_TIMESTAMP) - %d * 86400) < 600", days)
}

// TestSeed checks what the seed's header says it covers, at any time of day.
func TestSeed(t *testing.T) {
	t.Parallel()
	for name, now := range map[string]time.Time{
		"now":           {},
		"load time":     loadTime,
		"midnight":      day(0, 0, 0),
		"end of day":    day(1, 0, 0).Add(-time.Second),
		"leap day noon": time.Date(2028, time.February, 29, 12, 0, 0, 0, time.UTC),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := newEmptyDB(t, now)
			db.migrateUp()
			db.seed()
			const live = "events e WHERE e.deleted_at IS NULL AND "
			// Whoever a posted announcement was for: the members of its club, but not its author.
			const told = `(SELECT a.id, a.fk_author_id, a.posted_at, m.fk_club_id, m.fk_student_id FROM announcements a
				JOIN announcements_to_clubs o ON o.fk_announcement_id = a.id AND o.club_is_announcement_owner
				JOIN club_members m ON m.fk_club_id = o.fk_club_id AND m.fk_student_id <> a.fk_author_id
				WHERE a.status = 'posted') told`
			for _, fact := range []struct {
				what, from string
				want       int
			}{
				{"students", "students", 16},
				{"students with no email", "students WHERE email IS NULL", 1},
				{"admins", "admins", 2},
				{"clubs", "clubs", 9},
				{"verified clubs", "verified_clubs", 4},
				{"clubs with a logo", "clubs WHERE fk_logo_id IS NOT NULL", 2},
				{"clubs with no topic", "clubs c WHERE NOT EXISTS (SELECT 1 FROM club_tags t WHERE t.fk_club_id = c.id)", 0},
				{"clubs with three topics", "club_tags WHERE slot = 3", 1},
				{"posted past events", live + "e.status = 'posted' AND e.end_date <= UTC_TIMESTAMP()", 3},
				{"posted upcoming events", live + "e.status = 'posted' AND e.start_date > UTC_TIMESTAMP()", 2},
				{"ongoing events", live + "e.status = 'posted' AND UTC_TIMESTAMP() BETWEEN e.start_date AND e.end_date", 1},
				{"cancelled events", live + "e.status = 'cancelled'", 1},
				{"drafts", live + "e.status = 'draft'", 2},
				{"drafts with no location", live + "e.status = 'draft' AND e.location IS NULL", 1},
				{"multi-club events", "(SELECT fk_event_id FROM events_to_clubs GROUP BY fk_event_id HAVING COUNT(*) > 1) m", 3},
				{"events with no owner club", "events e WHERE NOT EXISTS (SELECT 1 FROM events_to_clubs c WHERE c.fk_event_id = e.id AND c.club_is_event_owner)", 0},
				{"events with no description row", "events e WHERE NOT EXISTS (SELECT 1 FROM event_descriptions d WHERE d.fk_event_id = e.id)", 1},
				{"events deleted more than 30 days ago", "events WHERE deleted_at < CURRENT_TIMESTAMP - INTERVAL 30 DAY", 1},
				{"events deleted 3 days ago", "events WHERE " + deletedAgo(3), 1},
				{"deleted events", "events WHERE deleted_at IS NOT NULL", 2},
				{"logos and flyers in use with no alt text", "images i WHERE i.alt_text IS NULL AND (i.id IN (SELECT fk_logo_id FROM clubs) OR i.id IN (SELECT fk_thumbnail_id FROM events))", 0},
				{"flyers also in their event's gallery", "events e JOIN event_images g ON g.fk_event_id = e.id AND g.fk_image_id = e.fk_thumbnail_id", 1},
				{"photos in two galleries", "(SELECT fk_image_id FROM event_images GROUP BY fk_image_id HAVING COUNT(*) = 2) p", 1},
				{"images deleted more than 30 days ago", "images WHERE deleted_at < CURRENT_TIMESTAMP - INTERVAL 30 DAY", 1},
				{"images deleted less than 30 days ago", "images WHERE deleted_at > CURRENT_TIMESTAMP - INTERVAL 30 DAY", 1},
				{"posted announcements", "announcements WHERE status = 'posted' AND deleted_at IS NULL", 3},
				{"draft announcements with no body", "announcements WHERE status = 'draft' AND body IS NULL AND deleted_at IS NULL", 1},
				{"announcements deleted 5 days ago", "announcements WHERE " + deletedAgo(5), 1},
				{"announcements deleted 40 days ago", "announcements WHERE " + deletedAgo(40), 1},
				{"history entries", "audit_log", 6},
				{"history entries by e-board members", "audit_log WHERE actor_role = 'eboard'", 2},
				{"history entries for several clubs", "audit_log WHERE JSON_LENGTH(club_ids) > 1", 3},
				{"created events in the history", "audit_log WHERE action = 'created' AND old_values IS NULL AND new_values IS NOT NULL", 1},
				{"deleted events in the history", "audit_log WHERE action = 'deleted' AND old_values IS NULL AND new_values IS NULL", 1},
				{"changes in the history", "audit_log WHERE action IN ('updated', 'cancelled') AND JSON_KEYS(old_values) = JSON_KEYS(new_values)", 4},
				{"notifications", "notifications", 14},
				{"members who should have one", told, 14},
				{"members who should have one and don't", told + ` LEFT JOIN notifications n
					ON n.fk_recipient_id = told.fk_student_id AND n.fk_announcement_id = told.id AND n.type = 'announcement.posted'
					AND n.fk_club_id = told.fk_club_id AND n.fk_actor_id = told.fk_author_id
					AND ABS(TIMESTAMPDIFF(SECOND, n.created_at, told.posted_at)) < 600
					WHERE n.id IS NULL`, 0},
				{"read notifications", "notifications WHERE read_at > created_at", 2},
				{"unread notifications", "notifications WHERE read_at IS NULL", 12},
				{"notifications about a deleted announcement", "notifications n JOIN announcements a ON a.id = n.fk_announcement_id WHERE a.deleted_at IS NOT NULL", 2},
				{"notifications out of order", "notifications a JOIN notifications b ON b.id > a.id AND b.created_at < a.created_at", 0},
				{"history entries by someone without that role", "audit_log a WHERE NOT EXISTS (SELECT 1 FROM club_members m WHERE m.fk_student_id = a.fk_actor_id AND m.role = a.actor_role AND m.fk_club_id MEMBER OF (a.club_ids))", 0},
			} {
				equal(t, fact.what, db.count(fact.from), fact.want)
			}

			equal(t, "clubs with two owners", db.rawIDs("SELECT fk_club_id FROM club_members WHERE role = 'owner' GROUP BY fk_club_id HAVING COUNT(*) = 2"), []string{fmt.Sprint(hunterCS)})
			equal(t, "clubs with one owner", db.count("(SELECT fk_club_id FROM club_members WHERE role = 'owner' GROUP BY fk_club_id HAVING COUNT(*) = 1) o"), 8)
			equal(t, "clubs with no club_info row", db.rawIDs("SELECT name FROM clubs WHERE id NOT IN (SELECT fk_club_id FROM club_info)"), []string{"Hiking Club"})
			equal(t, "the ongoing event", db.rawIDs("SELECT title FROM events WHERE UTC_TIMESTAMP() BETWEEN start_date AND end_date"), []string{"CS Office Hours"})
			equal(t, "clubs of the shared announcement", db.rawIDs("SELECT c.name FROM announcements_to_clubs a JOIN clubs c ON c.id = a.fk_club_id WHERE a.fk_announcement_id = 1 ORDER BY a.club_is_announcement_owner DESC, c.name"),
				[]string{"Hunter CS Club", "Girls Who Code @ Hunter", "Robotics Club"})
		})
	}
}
