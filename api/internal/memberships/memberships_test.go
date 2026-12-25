package memberships_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
)

// roles returns a club's members and their roles, straight from the database.
func roles(api *apitest.API, club int) map[string]string {
	api.Helper()
	rows, err := api.SQL.Query("SELECT fk_student_id, role FROM club_members WHERE fk_club_id = ?", club)
	if err != nil {
		api.Fatal(err)
	}
	defer rows.Close()
	members := map[string]string{}
	for rows.Next() {
		var student, role string
		if err := rows.Scan(&student, &role); err != nil {
			api.Fatal(err)
		}
		members[student] = role
	}
	if err := rows.Err(); err != nil {
		api.Fatal(err)
	}
	return members
}

func wantRoles(api *apitest.API, club int, want map[string]string) {
	api.Helper()
	if got := roles(api, club); !reflect.DeepEqual(got, want) {
		api.Errorf("members of club %d = %v, want %v", club, got, want)
	}
}

func TestJoin(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	// The Art Club isn't verified. The newcomer has never used the site before.
	for _, student := range []string{apitest.Li, apitest.Newcomer} {
		api.Send(student, "POST", "/clubs/7/members/me", "").Want(200, `{"message": "Successfully joined club", "clubId": 7, "joined": true}`)
	}
	want := map[string]string{apitest.Olivia: "owner", apitest.Li: "member", apitest.Newcomer: "member"}
	wantRoles(api, apitest.Art, want)

	// Joining again changes nothing, least of all an owner's role.
	for _, student := range []string{apitest.Li, apitest.Olivia} {
		api.Send(student, "POST", "/clubs/7/members/me", "").WantError(409, "You're already a member of this club")
	}
	api.Send("", "POST", "/clubs/7/members/me", "").WantError(401, "Missing or invalid token")
	wantRoles(api, apitest.Art, want)

	api.Send(apitest.Li, "POST", "/clubs/999/members/me", "").WantError(404, "Club with id 999 not found")
	api.Send(apitest.Li, "POST", "/clubs/art/members/me", "").WantError(400, "clubId must be a positive integer")
}

func TestLeave(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	api.Send(apitest.Li, "DELETE", "/clubs/3/members/me", "").Want(200, `{"message": "Successfully left club", "clubId": 3, "left": true}`)
	wantRoles(api, apitest.HunterCS, map[string]string{apitest.Shohruz: "owner", apitest.David: "owner"})
	api.Send(apitest.Li, "DELETE", "/clubs/3/members/me", "").WantError(404, "You aren't a member of a club with id 3")

	// An owner can leave while there's another, and then that one can't.
	api.Send(apitest.David, "DELETE", "/clubs/3/members/me", "").Want(200, `{"message": "Successfully left club", "clubId": 3, "left": true}`)
	api.Send(apitest.Shohruz, "DELETE", "/clubs/3/members/me", "").WantError(403, "You're the club's last owner, so you can't leave")
	api.Send("", "DELETE", "/clubs/3/members/me", "").WantError(401, "Missing or invalid token")
	wantRoles(api, apitest.HunterCS, map[string]string{apitest.Shohruz: "owner"})

	api.Send(apitest.Li, "DELETE", "/clubs/999/members/me", "").WantError(404, "You aren't a member of a club with id 999")
	api.Send(apitest.Li, "DELETE", "/clubs/cs/members/me", "").WantError(400, "clubId must be a positive integer")
}

func TestLastTwoOwnersLeaveAtOnce(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	owners := []string{apitest.Shohruz, apitest.David}
	got := apitest.AtOnce(2, func(i int) apitest.Response { return api.Send(owners[i], "DELETE", "/clubs/3/members/me", "") })
	if want := map[int]int{200: 1, 403: 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("statuses = %v, want %v", got, want)
	}
}

// A room full of new students joins a club, each one's first request to the API.
func TestManyJoinAtOnce(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	got := apitest.AtOnce(100, func(i int) apitest.Response {
		return api.Send(fmt.Sprintf("abababab-0000-0000-0000-%012d", i), "POST", "/clubs/9/members/me", "")
	})
	if !reflect.DeepEqual(got, map[int]int{200: 100}) {
		t.Errorf("statuses = %v, want 100 times 200", got)
	}
	if members := len(roles(api, apitest.Hiking)); members != 101 {
		t.Errorf("the club has %d members, want its owner and 100 more", members)
	}
}
