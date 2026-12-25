package me_test

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
)

func TestNotSignedIn(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	for _, path := range []string{"/me", "/me/clubs", "/me/events"} {
		api.Get("", path).WantError(401, "Missing or invalid token")
	}
}

func TestGet(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	api.Get(apitest.Kelly, "/me").Want(200, `{
		"message": "Successfully fetched student 11111111-1111-1111-1111-111111111111",
		"student": {"id": "11111111-1111-1111-1111-111111111111", "email": "kelly@example.com", "isAdmin": false}
	}`)
	api.Get(apitest.Kyle, "/me").Want(200, `{
		"message": "Successfully fetched student 22222222-2222-2222-2222-222222222222",
		"student": {"id": "22222222-2222-2222-2222-222222222222", "email": "kyle@example.com", "isAdmin": true}
	}`)

	// Someone new, with the access token the frontend sends, which has no email.
	api.Get(apitest.Newcomer, "/me").Want(200, `{
		"message": "Successfully fetched student 00000000-0000-0000-0000-000000000000",
		"student": {"id": "00000000-0000-0000-0000-000000000000", "email": null, "isAdmin": false}
	}`)
	// And someone new with an ID token, which has one.
	const other = "abababab-abab-abab-abab-abababababab"
	token := api.Cognito.Sign(t, api.Cognito.IDClaims(other, "new@example.com"), nil)
	api.SendWith(http.Header{"Authorization": {"Bearer " + token}}, "GET", "/me", "").Want(200, `{
		"message": "Successfully fetched student abababab-abab-abab-abab-abababababab",
		"student": {"id": "abababab-abab-abab-abab-abababababab", "email": "new@example.com", "isAdmin": false}
	}`)
}

func TestClubs(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	api.Get(apitest.Kelly, "/me/clubs").Want(200, `{
		"message": "Successfully fetched student 11111111-1111-1111-1111-111111111111",
		"clubs": [
			{"id": 1, "name": "Cooking Club", "verified": false, "role": "member"},
			{
				"id": 2, "name": "Girls Who Code @ Hunter",
				"thumbnailUrl": "https://images.test/clubs/2/thumbnails/a0000000-0000-0000-0000-000000000001.png",
				"verified": true, "role": "owner"
			}
		]
	}`)
	api.Get(apitest.James, "/me/clubs").Want(200, `{
		"message": "Successfully fetched student 66666666-6666-6666-6666-666666666666",
		"clubs": [{"id": 1, "name": "Cooking Club", "verified": false, "role": "eboard"}]
	}`)
	api.Get(apitest.Newcomer, "/me/clubs").Want(200, `{
		"message": "Successfully fetched student 00000000-0000-0000-0000-000000000000",
		"clubs": []
	}`)
}

func TestEvents(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	for _, test := range []struct {
		student, query string
		want           []int
	}{
		// Kelly is in GWC and the unverified Cooking Club. She owns GWC, but its drafts
		// aren't in this list.
		{apitest.Kelly, "", []int{apitest.Kickoff, apitest.Resume, apitest.Festival}},
		{apitest.Kelly, "?when=upcoming", []int{apitest.Resume, apitest.Festival}},
		{apitest.Kelly, "?when=past", []int{apitest.Kickoff}},
		{apitest.Kelly, "?limit=1&page=2", []int{apitest.Festival}},
		// Li is in GWC and Hunter CS, which hold the workshop together. It's listed once.
		{apitest.Li, "?when=upcoming", []int{apitest.OfficeHours, apitest.Resume, apitest.Hackathon}},
		// Olivia's Art Club only co-hosts the festival.
		{apitest.Olivia, "", []int{apitest.Festival}},
		{apitest.Newcomer, "", []int{}},
	} {
		if got := api.Get(test.student, "/me/events"+test.query).IDs("events"); !reflect.DeepEqual(got, test.want) {
			t.Errorf("GET /me/events%s for %s = %v, want %v", test.query, test.student, got, test.want)
		}
	}
	// Every club behind the event is there, and not only the caller's.
	var list struct {
		Events []struct {
			Owners struct {
				Owner      struct{ Name string }
				Associates []struct{ Name string }
			}
		}
	}
	api.Get(apitest.Olivia, "/me/events").Read(&list)
	if owners := list.Events[0].Owners; owners.Owner.Name != "Cooking Club" || len(owners.Associates) != 2 {
		t.Errorf("the festival's clubs = %+v", owners)
	}
	api.Get(apitest.Kelly, "/me/events?limit=0").WantError(400, "Invalid limit. Must be between 1 and 100.")
	api.Get(apitest.Kelly, "/me/events?when=now").WantError(400, "Invalid when. Use upcoming or past.")
}
