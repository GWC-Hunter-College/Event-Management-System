package client

import (
	"fmt"
	"slices"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/database/queries"
)

func mustLoad(t *testing.T, path string) string {
	t.Helper()
	statement, err := queries.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return statement
}

func sorted(values []string) []string {
	slices.Sort(values)
	return values
}

func gwcRow() clubRow {
	return clubRow{
		ID: gwc, Name: "Girls Who Code @ Hunter", ThumbnailURL: ptr(objectKeys[gwcLogo]),
		WebsiteURL:  ptr("https://www.example.com/gwc"),
		Description: ptr("Girls Who Code at Hunter College: workshops, hack nights and mentoring."),
		Tags:        tags{"technology", "women in stem", "community"}, MemberCount: 6, Verified: true,
	}
}

func (db *testDB) club(id int) clubRow {
	db.Helper()
	var row clubRow
	db.read(&row, "clubs/get/SELECT_club.sql", id)
	return row
}

// roles returns a club's members by role.
func (db *testDB) roles(club int) map[string]string {
	db.Helper()
	var rows []struct {
		Student string `db:"fk_student_id"`
		Role    string `db:"role"`
	}
	if err := db.client.conn.Select(&rows, "SELECT fk_student_id, role FROM club_members WHERE fk_club_id = ?", club); err != nil {
		db.Fatal(err)
	}
	roles := map[string]string{}
	for _, row := range rows {
		roles[row.Student] = row.Role
	}
	return roles
}

var clubQueryTests = map[string]func(*testDB){
	"clubs/list/SELECT_clubs.sql": func(db *testDB) {
		for verifiedOnly, want := range map[bool][]int{
			false: {art, cooking, drama, gwc, hiking, hunterCS, math, music, robotics},
			true:  {gwc, hunterCS, math, robotics},
		} {
			var rows []clubRow
			if err := db.choose(&rows, NewQuery("clubs/list/SELECT_clubs.sql", verifiedOnly)); err != nil {
				db.Fatal(err)
			}
			ids := []int{}
			for _, row := range rows {
				ids = append(ids, row.ID)
				switch row.ID {
				case gwc:
					want := gwcRow()
					want.WebsiteURL = nil // the list leaves it out
					equal(db.T, "GWC", row, want)
				case hiking: // no logo, no club_info row
					equal(db.T, "Hiking", row, clubRow{ID: hiking, Name: "Hiking Club", Tags: tags{"sports"}, MemberCount: 1})
				}
			}
			equal(db.T, fmt.Sprintf("clubs by name, verified only %v", verifiedOnly), ids, want)
		}
	},
	"clubs/get/SELECT_club.sql": func(db *testDB) {
		equal(db.T, "GWC", db.club(gwc), gwcRow())
		db.raw("DELETE FROM club_tags WHERE fk_club_id = ?", hiking)
		equal(db.T, "an unverified club with nothing optional", db.club(hiking),
			clubRow{ID: hiking, Name: "Hiking Club", Tags: tags{}, MemberCount: 1})
		db.noRow("clubs/get/SELECT_club.sql", noClub)
	},
	"clubs/get/EXISTS_club.sql": func(db *testDB) {
		equal(db.T, "an unverified club", db.value("clubs/get/EXISTS_club.sql", cooking), "1")
		equal(db.T, "no such club", db.value("clubs/get/EXISTS_club.sql", noClub), "0")
	},
	"clubs/create/INSERT_club.sql": func(db *testDB) {
		const path = "clubs/create/INSERT_club.sql"
		affected, id, err := db.exec(NewQuery(path, "Chess Club"))
		if err != nil || affected != 1 {
			db.Fatal(affected, err)
		}
		equal(db.T, "the new club", db.club(int(id)), clubRow{ID: int(id), Name: "Chess Club", Tags: tags{}})
		db.fails(errDuplicate, "uq_clubs_name", path, "chess CLUB")
	},
	"clubs/create/INSERT_club_info.sql": func(db *testDB) {
		const path = "clubs/create/INSERT_club_info.sql"
		db.run(path, hiking, "https://www.example.com/hiking", "Trails.")
		equal(db.T, "Hiking", db.club(hiking), clubRow{
			ID: hiking, Name: "Hiking Club", WebsiteURL: ptr("https://www.example.com/hiking"),
			Description: ptr("Trails."), Tags: tags{"sports"}, MemberCount: 1,
		})
		db.fails(errNoParent, "fk_club_info_club", path, noClub, nil, nil)
	},
	"clubs/create/INSERT_club_owner.sql": func(db *testDB) {
		const path = "clubs/create/INSERT_club_owner.sql"
		db.run(path, li, art)
		equal(db.T, "Art's members", db.roles(art), map[string]string{olivia: "owner", li: "owner"})
		db.fails(errNoParent, "fk_club_members_student", path, nobody, art)
	},
	"clubs/update/UPDATE_club.sql": func(db *testDB) {
		const path = "clubs/update/UPDATE_club.sql"
		equal(db.T, "rename", db.run(path, "Mathematics Club", math), int64(1))
		equal(db.T, "Math's name", db.club(math).Name, "Mathematics Club")
		equal(db.T, "the same name written back", db.run(path, "Mathematics Club", math), int64(0))
		db.fails(errDuplicate, "uq_clubs_name", path, "music club", math)
		equal(db.T, "no such club", db.run(path, "x", noClub), int64(0))
		equal(db.T, "clubs renamed", db.count("clubs WHERE name = 'Mathematics Club'"), 1)
	},
	"clubs/update/UPSERT_club_info.sql": func(db *testDB) {
		const path = "clubs/update/UPSERT_club_info.sql"
		db.run(path, hiking, nil, "Trails.") // no row yet
		db.run(path, gwc, "https://gwc.example.com", nil)
		equal(db.T, "Hiking's description", db.club(hiking).Description, ptr("Trails."))
		want := gwcRow()
		want.WebsiteURL, want.Description = ptr("https://gwc.example.com"), nil
		equal(db.T, "GWC", db.club(gwc), want)
		equal(db.T, "another club's description", db.club(art).Description, ptr("Open studio on Wednesdays."))
	},
	"clubs/tags/replace/DELETE_club_tags.sql": func(db *testDB) {
		equal(db.T, "GWC's topics", db.run("clubs/tags/replace/DELETE_club_tags.sql", gwc), int64(3))
		equal(db.T, "GWC's topics left", db.club(gwc).Tags, tags{})
		equal(db.T, "Hunter CS's topics", db.club(hunterCS).Tags, tags{"technology", "career"})
	},
	"clubs/tags/replace/INSERT_club_tag.sql": func(db *testDB) {
		const path = "clubs/tags/replace/INSERT_club_tag.sql"
		db.run(path, hiking, 3, "arts")
		db.run(path, hiking, 2, "women in stem")
		equal(db.T, "topics in slot order", db.club(hiking).Tags, tags{"sports", "women in stem", "arts"})
		db.fails(errCheck, "chk_club_tags_slot", path, hiking, 4, "career")
		db.fails(errNoParent, "fk_club_tags_topic", path, math, 2, "cooking")
		db.fails(errNoParent, "fk_club_tags_topic", path, math, 2, "Women In STEM")
		db.fails(errDuplicate, "uq_club_tags_club_tag", path, math, 2, "technology")
	},
	"clubs/members/create/INSERT_club_member.sql": func(db *testDB) {
		const path = "clubs/members/create/INSERT_club_member.sql" // club first
		equal(db.T, "a new member", db.run(path, art, li), int64(1))
		equal(db.T, "Art's members", db.roles(art), map[string]string{olivia: "owner", li: "member"})
		equal(db.T, "a member already", db.run(path, art, li), int64(0))
		equal(db.T, "the owner", db.run(path, art, olivia), int64(0))
		equal(db.T, "Art's members after joining again", db.roles(art), map[string]string{olivia: "owner", li: "member"})
		equal(db.T, "no such club", db.run(path, noClub, li), int64(0))
		equal(db.T, "no such student", db.run(path, art, nobody), int64(0))
	},
	"clubs/members/leave/DELETE_club_member.sql": func(db *testDB) {
		const path = "clubs/members/leave/DELETE_club_member.sql" // student first
		equal(db.T, "a member", db.run(path, sophia, gwc), int64(1))
		equal(db.T, "an e-board member", db.run(path, anthony, gwc), int64(1))
		equal(db.T, "the last owner", db.run(path, kelly, gwc), int64(0))
		equal(db.T, "not a member", db.run(path, maria, gwc), int64(0))
		equal(db.T, "GWC's members", db.roles(gwc), map[string]string{kelly: "owner", kyle: "eboard", li: "member", noEmail: "member"})
		equal(db.T, "their other clubs", db.roles(cooking), map[string]string{maria: "owner", james: "eboard", anthony: "member", kelly: "member"})

		equal(db.T, "one of two owners", db.run(path, shohruz, hunterCS), int64(1))
		equal(db.T, "the owner who's left", db.run(path, david, hunterCS), int64(0))
		equal(db.T, "Hunter CS's members", db.roles(hunterCS), map[string]string{david: "owner", li: "member"})
	},
	"clubs/members/list/SELECT_club_members.sql": func(db *testDB) {
		const path = "clubs/members/list/SELECT_club_members.sql"
		list := func(role any, limit, offset int) []personRow {
			var rows []personRow
			if err := db.choose(&rows, NewQuery(path, gwc, role, limit, offset)); err != nil {
				db.Fatal(err)
			}
			return rows
		}
		owner := personRow{kelly, ptr("kelly@example.com"), ptr("Kelly"), ptr("Smith"), "owner"}
		board := []personRow{
			{anthony, ptr("anthony@example.com"), ptr("Anthony"), ptr("Brown"), "eboard"},
			{kyle, ptr("kyle@example.com"), ptr("Kyle"), ptr("Jones"), "eboard"},
		}
		// Nothing says where a member with no name sorts, so give this one a name.
		db.raw("INSERT INTO student_info (fk_student_id, first_name, last_name) VALUES (?, 'Ada', 'Young')", noEmail)
		members := []personRow{
			{sophia, ptr("sophia@example.com"), ptr("Sophia"), ptr("Wang"), "member"},
			{noEmail, nil, ptr("Ada"), ptr("Young"), "member"},
			{li, ptr("li@example.com"), ptr("Li"), ptr("Zhang"), "member"},
		}
		everyone := slices.Concat([]personRow{owner}, board, members)
		equal(db.T, "everyone", list(nil, 50, 0), everyone)
		equal(db.T, "owners", list("owner", 50, 0), []personRow{owner})
		equal(db.T, "the e-board list, with owners", list("eboard", 50, 0), everyone[:3])
		equal(db.T, "members only", list("member", 50, 0), members)
		equal(db.T, "the second page of two", list(nil, 2, 2), everyone[2:4])

		// A member with no student_info row is still listed.
		db.raw("DELETE FROM student_info WHERE fk_student_id = ?", kelly)
		equal(db.T, "an owner with no name", list("owner", 50, 0), []personRow{{kelly, ptr("kelly@example.com"), nil, nil, "owner"}})
	},
	"clubs/members/update_role/SELECT_club_owners_for_update.sql": func(db *testDB) {
		err := db.tx(func(tx runner) error {
			for club, want := range map[int][]string{gwc: {kelly}, hunterCS: {shohruz, david}, noClub: nil} {
				var got []string
				if err := tx.choose(&got, NewQuery("clubs/members/update_role/SELECT_club_owners_for_update.sql", club)); err != nil {
					return err
				}
				equal(db.T, "owners", sorted(got), want)
			}
			return nil
		})
		if err != nil {
			db.Fatal(err)
		}
	},
	"clubs/members/update_role/UPDATE_club_member_role.sql": func(db *testDB) {
		const path = "clubs/members/update_role/UPDATE_club_member_role.sql"
		for _, change := range []struct {
			what, student, role string
			affected            int64
		}{
			{"member to e-board", sophia, "eboard", 1},
			{"already e-board", sophia, "eboard", 0},
			{"e-board to member", sophia, "member", 1},
			{"an unknown role", sophia, "admin", 0},
			{"not a member", maria, "eboard", 0},
			{"the last owner to e-board", kelly, "eboard", 0},
			{"the last owner to member", kelly, "member", 0},
			{"the last owner to owner", kelly, "owner", 0},
			{"member to owner", li, "owner", 1},
			{"one of two owners to e-board", kelly, "eboard", 1},
			{"the owner who's left", li, "member", 0},
		} {
			equal(db.T, change.what, db.run(path, gwc, change.student, change.role), change.affected)
		}
		equal(db.T, "GWC's members", db.roles(gwc),
			map[string]string{kelly: "eboard", anthony: "eboard", kyle: "eboard", sophia: "member", li: "owner", noEmail: "member"})
		// Li's and Kelly's roles in their other clubs don't change.
		equal(db.T, "Hunter CS's members", db.roles(hunterCS), map[string]string{shohruz: "owner", david: "owner", li: "member"})
		equal(db.T, "Cooking's members", db.roles(cooking), map[string]string{maria: "owner", james: "eboard", anthony: "member", kelly: "member"})
	},
	"clubs/events/list/SELECT_club_events.sql": func(db *testDB) {
		const path = "clubs/events/list/SELECT_club_events.sql"
		for club, linked := range map[int][]int{
			cooking: {festival}, gwc: {kickoff, resume}, hunterCS: {resume, hackathon, officeHours},
			math: {hackathon, orientation}, drama: {festival}, robotics: {hackathon, demoDay},
			art: {festival}, music: {}, hiking: {}, noClub: {},
		} {
			db.checkEventList(path, linked, club)
		}
		// Each row still has every linked club, not only the one asked for.
		equal(db.T, "the hackathon in Math's list", db.events(path, math, "upcoming", nil, nil, 50, 0), []eventRow{hackathonRow()})
	},
	"clubs/events/drafts/SELECT_club_drafts.sql": func(db *testDB) {
		const path = "clubs/events/drafts/SELECT_club_drafts.sql"
		// Last updated 1 hour and 4 days ago.
		equal(db.T, "GWC's drafts", db.eventIDs(path, gwc, 50, 0), []int{gameNight, speakers})
		equal(db.T, "the second page of one", db.eventIDs(path, gwc, 1, 1), []int{speakers})
		equal(db.T, "a club with none", db.eventIDs(path, hunterCS, 50, 0), []int{})
		db.raw("INSERT INTO events_to_clubs VALUES (?, ?, FALSE)", speakers, hunterCS)
		equal(db.T, "a co-host's drafts", db.eventIDs(path, hunterCS, 50, 0), []int{speakers})
		db.raw("UPDATE events SET deleted_at = CURRENT_TIMESTAMP WHERE id = ?", gameNight)
		equal(db.T, "GWC's drafts after a delete", db.eventIDs(path, gwc, 50, 0), []int{speakers})
	},
	"clubs/thumbnails/confirm/SELECT_club_logo_for_update.sql": func(db *testDB) {
		const path = "clubs/thumbnails/confirm/SELECT_club_logo_for_update.sql"
		var logo, none clubLogo
		db.read(&logo, path, gwc)
		equal(db.T, "GWC's logo", logo, clubLogo{"Girls Who Code @ Hunter", ptr(gwcLogo)})
		db.read(&none, path, cooking)
		equal(db.T, "a club with no logo", none, clubLogo{"Cooking Club", nil})
		db.noRow(path, noClub)
	},
	"clubs/thumbnails/confirm/UPDATE_club_logo.sql": func(db *testDB) {
		const path = "clubs/thumbnails/confirm/UPDATE_club_logo.sql"
		equal(db.T, "a new logo", db.run(path, groupPhoto, gwc), int64(1))
		equal(db.T, "GWC's logo", db.club(gwc).ThumbnailURL, ptr(objectKeys[groupPhoto]))
		equal(db.T, "Hunter CS's logo", db.club(hunterCS).ThumbnailURL, ptr(objectKeys[csLogo]))
		db.fails(errNoParent, "fk_clubs_logo", path, noImage, gwc)
	},
	"clubs/verification/create/INSERT_verified_club.sql": func(db *testDB) {
		const path = "clubs/verification/create/INSERT_verified_club.sql"
		equal(db.T, "an unverified club", db.run(path, cooking), int64(1))
		equal(db.T, "Cooking is verified", db.club(cooking).Verified, true)
		equal(db.T, "a verified club", db.run(path, cooking), int64(0))
		equal(db.T, "no such club", db.run(path, noClub), int64(0))
		equal(db.T, "verified clubs", db.count("verified_clubs"), 5)
	},
	"clubs/verification/delete/DELETE_verified_club.sql": func(db *testDB) {
		const path = "clubs/verification/delete/DELETE_verified_club.sql"
		equal(db.T, "a verified club", db.run(path, gwc), int64(1))
		want := gwcRow()
		want.Verified = false
		equal(db.T, "GWC keeps the rest", db.club(gwc), want)
		equal(db.T, "a club that isn't verified", db.run(path, gwc), int64(0))
		equal(db.T, "verified clubs", db.count("verified_clubs"), 3)
	},
	"clubs/announcements/list/SELECT_club_announcements.sql": func(db *testDB) {
		const path = "clubs/announcements/list/SELECT_club_announcements.sql"
		for club, want := range map[int][]int{
			gwc:      {welcome, roomChange, registration}, // by posted_at, though welcome was drafted first
			hunterCS: {registration},                      // its other one is deleted
			robotics: {registration},
			drama:    {}, // only a deleted one
			noClub:   {},
		} {
			equal(db.T, fmt.Sprintf("announcements of club %d", club), db.announcementIDs(path, club, 50, 0), want)
		}
		equal(db.T, "the first page of two", db.announcementIDs(path, gwc, 2, 0), []int{welcome, roomChange})
		equal(db.T, "the second page of two", db.announcementIDs(path, gwc, 2, 2), []int{registration})
	},
	"clubs/announcements/drafts/SELECT_club_announcement_drafts.sql": func(db *testDB) {
		const path = "clubs/announcements/drafts/SELECT_club_announcement_drafts.sql"
		equal(db.T, "GWC's drafts", db.announcementIDs(path, gwc, 50, 0), []int{mentorship})
		equal(db.T, "a club with none", db.announcementIDs(path, hunterCS, 50, 0), []int{})
		// A newer draft with an older update, and a deleted one.
		db.raw("INSERT INTO announcements (id, title, updated_at) VALUES (20, 'x', CURRENT_TIMESTAMP - INTERVAL 1 DAY)")
		db.raw("INSERT INTO announcements (id, title, updated_at, deleted_at) VALUES (21, 'x', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)")
		db.raw("INSERT INTO announcements_to_clubs VALUES (20, ?, TRUE), (21, ?, TRUE)", gwc, gwc)
		equal(db.T, "by last update", db.announcementIDs(path, gwc, 50, 0), []int{mentorship, 20})
		equal(db.T, "the second page of one", db.announcementIDs(path, gwc, 1, 1), []int{20})
	},
}

type clubLogo struct {
	Name   string  `db:"name"`
	LogoID *string `db:"fk_logo_id"`
}
