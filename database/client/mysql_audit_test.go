package client

import "time"

type auditRow struct {
	Type      string    `db:"entity_type"`
	EntityID  int       `db:"entity_id"`
	Label     string    `db:"entity_label"`
	Action    string    `db:"action"`
	ActorID   *string   `db:"fk_actor_id"`
	ActorRole *string   `db:"actor_role"`
	ClubIDs   clubIDs   `db:"club_ids"`
	Old       *string   `db:"old_values"`
	New       *string   `db:"new_values"`
	CreatedAt time.Time `db:"created_at"`
}

// lastEntry returns the newest entry in the edit history.
func (db *testDB) lastEntry() auditRow {
	db.Helper()
	var row auditRow
	db.rawGet(&row, `SELECT entity_type, entity_id, entity_label, action, fk_actor_id, actor_role, club_ids, old_values, new_values, created_at
		FROM audit_log ORDER BY id DESC LIMIT 1`)
	return row
}

var auditQueryTests = map[string]func(*testDB){
	"audit/create/INSERT_audit_entry.sql": func(db *testDB) {
		const path = "audit/create/INSERT_audit_entry.sql"
		const leaver = "13131313-1313-1313-1313-131313131313" // in no club, so the row can be deleted
		db.run("students/ensure/UPSERT_student_sub_only.sql", leaver)

		equal(db.T, "rows added", db.run(path, "event", hackathon, "Hackathon", "updated", leaver, "eboard", "[3, 4]", `{"title": "Hack"}`, `{"title": "Hackathon"}`), int64(1))
		want := auditRow{"event", hackathon, "Hackathon", "updated", ptr(leaver), ptr("eboard"), clubIDs{hunterCS, math}, ptr(`{"title": "Hack"}`), ptr(`{"title": "Hackathon"}`), loadTime}
		equal(db.T, "the entry", db.lastEntry(), want)
		db.raw("DELETE FROM students WHERE id = ?", leaver)
		want.ActorID = nil
		equal(db.T, "the entry once the student is gone", db.lastEntry(), want)

		// The history has to outlive what it describes.
		db.run(path, "club", noClub, "Chess Club", "deleted", kelly, nil, "[]", nil, nil)
		equal(db.T, "an entry with nothing but its action", db.lastEntry(), auditRow{"club", noClub, "Chess Club", "deleted", ptr(kelly), nil, clubIDs{}, nil, nil, loadTime})

		// The seed's entries 2 and 4 are the hackathon's, which Math co-hosts.
		equal(db.T, "Math's entries", db.count("audit_log WHERE ? MEMBER OF (club_ids)", math), 3)

		db.fails(errEnum, "entity_type", path, "student", 1, "x", "updated", kelly, nil, "[2]", nil, nil)
		db.fails(errEnum, "action", path, "club", gwc, "x", "renamed", kelly, nil, "[2]", nil, nil)
		db.fails(errEnum, "actor_role", path, "club", gwc, "x", "updated", kelly, "member", "[2]", nil, nil)
		db.fails(errNoParent, "fk_audit_log_actor", path, "club", gwc, "x", "updated", nobody, nil, "[2]", nil, nil)
		db.fails(errNull, "club_ids", path, "club", gwc, "x", "updated", kelly, nil, nil, nil, nil)
	},
	"audit/create/SELECT_actor_role.sql": func(db *testDB) {
		const path = "audit/create/SELECT_actor_role.sql"
		db.raw("UPDATE club_members SET role = 'owner' WHERE fk_student_id = ? AND fk_club_id = ?", anthony, cooking)
		for _, test := range []struct{ who, student, clubs, want string }{
			{"an owner", kelly, "[2]", "owner"},
			{"an e-board member", kyle, "[2]", "eboard"},
			{"an owner of one club and a member of the other", kelly, "[1, 2]", "owner"},
			{"an owner of one club, on the e-board of the other", anthony, "[1, 2]", "owner"},
			{"the same, the other way round", anthony, "[2, 1]", "owner"},
			{"an owner of a club that isn't listed", anthony, "[2, 3]", "eboard"},
		} {
			equal(db.T, test.who, db.value(path, test.student, test.clubs), test.want)
		}
		db.noRow(path, sophia, "[2]") // a member
		db.noRow(path, fatima, "[2]") // an admin
		db.noRow(path, kelly, "[]")
	},
}
