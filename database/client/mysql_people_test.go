package client

import "fmt"

type studentRow struct {
	ID    string  `db:"id"`
	Email *string `db:"email"`
}

var studentQueryTests = map[string]func(*testDB){
	"students/ensure/EXISTS_student_by_sub.sql": func(db *testDB) {
		const path = "students/ensure/EXISTS_student_by_sub.sql"
		equal(db.T, "a student", db.value(path, kelly), "1")
		db.noRow(path, nobody)
	},
	"students/ensure/UPSERT_student.sql": func(db *testDB) {
		const path = "students/ensure/UPSERT_student.sql"
		db.run(path, nobody, "new@example.com")
		db.run(path, noEmail, "found@example.com")
		db.run(path, kelly, "kelly@new.example.com")
		equal(db.T, "students", db.count("students"), 17)
		equal(db.T, "emails", db.rawIDs("SELECT email FROM students WHERE id IN (?, ?, ?) ORDER BY id", nobody, kelly, noEmail),
			[]string{"new@example.com", "kelly@new.example.com", "found@example.com"})
	},
	"students/ensure/UPSERT_student_sub_only.sql": func(db *testDB) {
		const path = "students/ensure/UPSERT_student_sub_only.sql"
		db.run(path, nobody)
		db.run(path, kelly)
		equal(db.T, "students", db.count("students"), 17)
		equal(db.T, "new students with no email", db.count("students WHERE id = ? AND email IS NULL", nobody), 1)
		equal(db.T, "the existing email", db.rawIDs("SELECT email FROM students WHERE id = ?", kelly), []string{"kelly@example.com"})
	},
	"me/get/SELECT_student_by_sub.sql": func(db *testDB) {
		const path = "me/get/SELECT_student_by_sub.sql"
		var got, withoutEmail studentRow
		db.read(&got, path, kelly)
		equal(db.T, "kelly", got, studentRow{kelly, ptr("kelly@example.com")})
		db.read(&withoutEmail, path, noEmail)
		equal(db.T, "a student with no email", withoutEmail, studentRow{noEmail, nil})
		db.noRow(path, nobody)
	},
	"me/clubs/list/SELECT_student_clubs.sql": func(db *testDB) {
		type membership struct {
			ID           int     `db:"id"`
			Name         string  `db:"name"`
			ThumbnailURL *string `db:"thumbnail_url"`
			Verified     bool    `db:"verified"`
			Role         string  `db:"role"`
		}
		for student, want := range map[string][]membership{
			kelly:  {{cooking, "Cooking Club", nil, false, "member"}, {gwc, "Girls Who Code @ Hunter", ptr(objectKeys[gwcLogo]), true, "owner"}},
			james:  {{cooking, "Cooking Club", nil, false, "eboard"}},
			fatima: {{hiking, "Hiking Club", nil, false, "owner"}, {math, "Math Club", nil, true, "member"}},
			nobody: nil,
		} {
			var got []membership
			if err := db.choose(&got, NewQuery("me/clubs/list/SELECT_student_clubs.sql", student)); err != nil {
				db.Fatal(err)
			}
			equal(db.T, "clubs of "+student, got, want)
		}
	},
	"me/events/list/SELECT_student_events.sql": func(db *testDB) {
		const path = "me/events/list/SELECT_student_events.sql"
		// Every event linked to a club the student is in, whatever their role.
		for student, linked := range map[string][]int{
			kelly:   {kickoff, resume, festival},
			anthony: {kickoff, resume, festival},
			sophia:  {kickoff, resume},
			li:      {kickoff, resume, hackathon, officeHours}, // resume once, through two clubs
			fatima:  {hackathon, orientation},
			ryan:    {}, // only a deleted event
			nobody:  {},
		} {
			db.checkEventList(path, linked, student)
		}
		// Each row still has every linked club, not only the student's.
		rows := db.events(path, fatima, "upcoming", nil, nil, 50, 0)
		equal(db.T, "the hackathon for a Math member", rows, []eventRow{hackathonRow()})
	},
}

// permission is one check's answer for each kind of caller.
type permission struct {
	path    string
	args    func(student string) []any
	allowed map[string]bool
}

func (db *testDB) checkPermission(check permission) {
	db.Helper()
	for student, allowed := range check.allowed {
		want := "0"
		if allowed {
			want = "1"
		}
		args := check.args(student)
		equal(db.T, fmt.Sprintf("%s%v", check.path, args), db.value(check.path, args...), want)
	}
}

func studentThen(id int) func(string) []any {
	return func(student string) []any { return []any{student, id} }
}

var authorizationQueryTests = map[string]func(*testDB){
	"authorization/admins/is_admin/IS_admin.sql": func(db *testDB) {
		db.checkPermission(permission{
			"authorization/admins/is_admin/IS_admin.sql",
			func(student string) []any { return []any{student} },
			map[string]bool{fatima: true, kyle: true, kelly: false, anthony: false, sophia: false, nobody: false},
		})
	},
	"authorization/clubs/is_member/IS_club_member.sql": func(db *testDB) {
		const path = "authorization/clubs/is_member/IS_club_member.sql"
		db.checkPermission(permission{path, studentThen(gwc), map[string]bool{
			sophia: true, anthony: true, kelly: true, // member, e-board, owner
			fatima: false, // an admin with no role here
			maria:  false, // the owner of another club
			nobody: false,
		}})
		equal(db.T, "a club that doesn't exist", db.value(path, kelly, noClub), "0")
	},
	"authorization/clubs/can_manage/IS_student_authorized_club.sql": func(db *testDB) {
		const path = "authorization/clubs/can_manage/IS_student_authorized_club.sql"
		db.checkPermission(permission{path, studentThen(gwc), map[string]bool{
			anthony: true, kelly: true, sophia: false, fatima: false, maria: false, nobody: false,
		}})
		// Kelly owns GWC and is only a member of Cooking.
		equal(db.T, "an owner elsewhere", db.value(path, kelly, cooking), "0")
		equal(db.T, "a club that doesn't exist", db.value(path, kelly, noClub), "0")
	},
	"authorization/clubs/is_owner/IS_club_owner.sql": func(db *testDB) {
		const path = "authorization/clubs/is_owner/IS_club_owner.sql"
		db.checkPermission(permission{path, studentThen(gwc), map[string]bool{
			kelly: true, anthony: false, sophia: false, fatima: false, maria: false, nobody: false,
		}})
		db.checkPermission(permission{path, studentThen(hunterCS), map[string]bool{shohruz: true, david: true, li: false}})
	},
	"authorization/clubs/is_verified/IS_club_verified.sql": func(db *testDB) {
		const path = "authorization/clubs/is_verified/IS_club_verified.sql"
		for club, want := range map[int]string{
			gwc: "1", hunterCS: "1", math: "1", robotics: "1",
			cooking: "0", drama: "0", art: "0", music: "0", hiking: "0", noClub: "0",
		} {
			equal(db.T, fmt.Sprintf("club %d", club), db.value(path, club), want)
		}
		db.run("clubs/verification/delete/DELETE_verified_club.sql", gwc)
		db.run("clubs/verification/create/INSERT_verified_club.sql", cooking)
		equal(db.T, "a club that lost it", db.value(path, gwc), "0")
		equal(db.T, "a club that got it", db.value(path, cooking), "1")
	},
	"authorization/events/is_host_verified/IS_event_host_verified.sql": func(db *testDB) {
		const path = "authorization/events/is_host_verified/IS_event_host_verified.sql"
		for event, want := range map[int]string{
			resume: "1", hackathon: "1", gameNight: "1", demoDay: "1", // hosted by GWC, Hunter CS, GWC and Robotics
			festival: "0", musicNight: "0", noEvent: "0", // hosted by Cooking and Music
		} {
			equal(db.T, fmt.Sprintf("event %d", event), db.value(path, event), want)
		}
		// Only the host counts. A co-host's verification neither helps nor hurts.
		db.run("events/create/INSERT_event_club_link.sql", festival, gwc, false)
		db.run("events/create/INSERT_event_club_link.sql", resume, cooking, false)
		equal(db.T, "a verified co-host", db.value(path, festival), "0")
		equal(db.T, "an unverified co-host", db.value(path, resume), "1")
		db.run("clubs/verification/delete/DELETE_verified_club.sql", gwc)
		equal(db.T, "a host that lost it", db.value(path, resume), "0")
		// Hunter CS, a verified co-host, doesn't take the host's place.
		db.raw("DELETE FROM events_to_clubs WHERE fk_event_id = ? AND club_is_event_owner = TRUE", resume)
		equal(db.T, "no host", db.value(path, resume), "0")
	},
	"authorization/events/can_manage/IS_student_authorized_event.sql": func(db *testDB) {
		const path = "authorization/events/can_manage/IS_student_authorized_event.sql"
		eventThen := func(event int) func(string) []any {
			return func(student string) []any { return []any{event, student} }
		}
		// Owned by GWC, with Hunter CS as co-host.
		db.checkPermission(permission{path, eventThen(resume), map[string]bool{
			kelly: true, anthony: true, shohruz: true, // owner, e-board, co-host's owner
			sophia: false, li: false, fatima: false, maria: false, nobody: false,
		}})
		// Owned by Cooking, with Drama and Art. Kelly is only a member of Cooking.
		db.checkPermission(permission{path, eventThen(festival), map[string]bool{
			maria: true, james: true, nina: true, olivia: true, kelly: false, fatima: false, ryan: false,
		}})
		equal(db.T, "an event that doesn't exist", db.value(path, noEvent, kelly), "0")
	},
	"authorization/events/manages_owner_club/IS_student_owner_club_manager.sql": func(db *testDB) {
		const path = "authorization/events/manages_owner_club/IS_student_owner_club_manager.sql"
		db.checkPermission(permission{path, studentThen(resume), map[string]bool{
			kelly: true, anthony: true,
			shohruz: false, // the co-host's owner
			sophia:  false, li: false, fatima: false, maria: false, nobody: false,
		}})
		// The restore route asks this about deleted events.
		db.checkPermission(permission{path, studentThen(musicNight), map[string]bool{ryan: true, kelly: false}})
	},
	"authorization/announcements/can_manage/IS_student_authorized_announcement.sql": func(db *testDB) {
		const path = "authorization/announcements/can_manage/IS_student_authorized_announcement.sql"
		// Owned by Hunter CS, with GWC and Robotics.
		db.checkPermission(permission{path, studentThen(registration), map[string]bool{
			shohruz: true, david: true, anthony: true, kelly: true, ethan: true,
			li: false, sophia: false, fatima: false, maria: false, nobody: false,
		}})
		equal(db.T, "an announcement that doesn't exist", db.value(path, kelly, noAnnouncement), "0")
	},
	"authorization/announcements/manages_owner_club/IS_student_announcement_owner_club_manager.sql": func(db *testDB) {
		const path = "authorization/announcements/manages_owner_club/IS_student_announcement_owner_club_manager.sql"
		db.checkPermission(permission{path, studentThen(registration), map[string]bool{
			shohruz: true, david: true,
			anthony: false, kelly: false, ethan: false, // co-owning clubs don't count
			li: false, fatima: false, maria: false, nobody: false,
		}})
		// GWC's own announcement, for its e-board.
		db.checkPermission(permission{path, studentThen(roomChange), map[string]bool{kelly: true, anthony: true, sophia: false, fatima: false}})
		// The restore route asks this about deleted announcements.
		db.checkPermission(permission{path, studentThen(hoursCancelled), map[string]bool{shohruz: true, kelly: false}})
	},
}

type adminRow struct {
	StudentID string  `db:"student_id"`
	Email     *string `db:"email"`
	FirstName *string `db:"first_name"`
	LastName  *string `db:"last_name"`
}

var (
	kyleAdmin   = adminRow{kyle, ptr("kyle@example.com"), ptr("Kyle"), ptr("Jones")}
	fatimaAdmin = adminRow{fatima, ptr("fatima@example.com"), nil, nil} // no student_info row
)

var adminQueryTests = map[string]func(*testDB){
	"admins/list/SELECT_admins.sql": func(db *testDB) {
		var got []adminRow
		if err := db.choose(&got, NewQuery("admins/list/SELECT_admins.sql")); err != nil {
			db.Fatal(err)
		}
		equal(db.T, "admins by email", got, []adminRow{fatimaAdmin, kyleAdmin})
	},
	"admins/get/SELECT_admin.sql": func(db *testDB) {
		const path = "admins/get/SELECT_admin.sql"
		var got adminRow
		db.read(&got, path, kyle)
		equal(db.T, "kyle", got, kyleAdmin)
		db.noRow(path, kelly)
		db.noRow(path, nobody)
	},
	"admins/create/INSERT_admin.sql": func(db *testDB) {
		const path = "admins/create/INSERT_admin.sql"
		equal(db.T, "a student", db.run(path, kelly), int64(1))
		equal(db.T, "an admin already", db.run(path, kyle), int64(0))
		equal(db.T, "not a student", db.run(path, nobody), int64(0))
		equal(db.T, "admins", db.rawIDs("SELECT fk_student_id FROM admins ORDER BY fk_student_id"), []string{kelly, kyle, fatima})
	},
	"admins/delete/SELECT_admins_for_update.sql": func(db *testDB) {
		err := db.tx(func(tx runner) error {
			var got []string
			err := tx.choose(&got, NewQuery("admins/delete/SELECT_admins_for_update.sql"))
			equal(db.T, "locked admins", sorted(got), []string{kyle, fatima})
			return err
		})
		if err != nil {
			db.Fatal(err)
		}
	},
	"admins/delete/DELETE_admin.sql": func(db *testDB) {
		const path = "admins/delete/DELETE_admin.sql"
		equal(db.T, "a student who isn't an admin", db.run(path, kelly), int64(0))
		equal(db.T, "one of two admins", db.run(path, kyle), int64(1))
		equal(db.T, "the last admin", db.run(path, fatima), int64(0))
		equal(db.T, "admins", db.rawIDs("SELECT fk_student_id FROM admins"), []string{fatima})
		equal(db.T, "students", db.count("students"), 16)
	},
}
