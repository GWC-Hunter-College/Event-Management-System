package clubs_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/clubs"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

func TestList(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	// Nobody is signed in for any of these.
	const verified = `{
		"message": "Successfully fetched 4 clubs",
		"clubs": [
			{
				"id": 2, "name": "Girls Who Code @ Hunter",
				"thumbnailUrl": "https://images.test/clubs/2/thumbnails/a0000000-0000-0000-0000-000000000001.png",
				"description": "Girls Who Code at Hunter College: workshops, hack nights and mentoring.",
				"tags": ["technology", "women in stem", "community"], "memberCount": 6, "verified": true
			},
			{
				"id": 3, "name": "Hunter CS Club",
				"thumbnailUrl": "https://images.test/clubs/3/thumbnails/a0000000-0000-0000-0000-000000000002.png",
				"description": "Talks, office hours and the fall hackathon.",
				"tags": ["technology", "career"], "memberCount": 3, "verified": true
			},
			{"id": 4, "name": "Math Club", "description": null, "tags": ["technology"], "memberCount": 2, "verified": true},
			{
				"id": 6, "name": "Robotics Club", "description": "Build robots for the spring competition.",
				"tags": ["technology"], "memberCount": 1, "verified": true
			}
		]
	}`
	api.Get("", "/clubs").Want(200, verified)
	api.Get("", "/clubs?verified=true").Want(200, verified)

	// Every club, by name.
	var all struct {
		Clubs []struct {
			ID       int
			Verified bool
		}
	}
	api.Get("", "/clubs?verified=all").Read(&all)
	got := map[int]bool{}
	for _, club := range all.Clubs {
		got[club.ID] = club.Verified
	}
	if want := map[int]bool{1: false, 2: true, 3: true, 4: true, 5: false, 6: true, 7: false, 8: false, 9: false}; !reflect.DeepEqual(got, want) {
		t.Errorf("clubs with verified=all, and whether each is verified = %v, want %v", got, want)
	}
	byName := []int{apitest.Art, apitest.Cooking, apitest.Drama, apitest.GWC, apitest.Hiking, apitest.HunterCS, apitest.Math, apitest.Music, apitest.Robotics}
	if ids := api.Get("", "/clubs?verified=all").IDs("clubs"); !reflect.DeepEqual(ids, byName) {
		t.Errorf("order = %v, want %v", ids, byName)
	}

	for _, value := range []string{"TRUE", "false", "1", ""} {
		api.Get("", "/clubs?verified="+value).WantError(400, "Invalid verified. Use true or all.")
	}
	api.Get("", "/clubs?verified=%zz").WantError(400, "The query string is malformed")

	api.Run("DELETE FROM verified_clubs")
	api.Get("", "/clubs").Want(200, `{"message": "Successfully fetched 0 clubs", "clubs": []}`)
}

func TestGet(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	api.Get("", "/clubs/2").Want(200, `{
		"message": "Successfully fetched club 2",
		"club": {
			"id": 2, "name": "Girls Who Code @ Hunter",
			"thumbnailUrl": "https://images.test/clubs/2/thumbnails/a0000000-0000-0000-0000-000000000001.png",
			"website_url": "https://www.example.com/gwc",
			"description": "Girls Who Code at Hunter College: workshops, hack nights and mentoring.",
			"tags": ["technology", "women in stem", "community"], "memberCount": 6, "verified": true
		}
	}`)
	// An unverified club opens by direct link. This one has no logo and no details.
	api.Get("", "/clubs/9").Want(200, `{
		"message": "Successfully fetched club 9",
		"club": {
			"id": 9, "name": "Hiking Club", "website_url": null, "description": null,
			"tags": ["sports"], "memberCount": 1, "verified": false
		}
	}`)

	api.Get("", "/clubs/999").WantError(404, "Club with id 999 not found")
	for _, id := range []string{"gwc", "0", "-2", "2.0", "2147483648", "2%20OR%201=1"} {
		api.Get("", "/clubs/"+id).WantError(400, "clubId must be a positive integer")
	}
}

func TestRequireManager(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	const refused = "403: Only the club's e-board and owners can do this"
	for _, test := range []struct {
		who, student string
		club         int
		want         string // "" when they're let through
	}{
		{"an owner", apitest.Kelly, apitest.GWC, ""},
		{"an e-board member", apitest.Anthony, apitest.GWC, ""},
		{"an owner of an unverified club", apitest.Maria, apitest.Cooking, ""},
		{"a member", apitest.Li, apitest.GWC, refused},
		{"an owner of another club", apitest.Kelly, apitest.HunterCS, refused},
		{"an admin", apitest.Fatima, apitest.GWC, refused},
		{"a student in no club", apitest.Newcomer, apitest.GWC, refused},
		{"an unknown club", apitest.Kelly, 999, "404: Club with id 999 not found"},
	} {
		apitest.WantRefusal(t, test.who, clubs.RequireManager(context.Background(), api.DB, test.student, test.club), test.want)
	}
}

// A club can be gone by the time a change locks it.
func TestLockLogo(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	ctx := context.Background()
	apitest.WantRefusal(t, "an unknown club", api.DB.WithTx(ctx, func(tx *client.Tx) error {
		_, err := clubs.LockLogo(ctx, tx, 999)
		return err
	}), "404: Club with id 999 not found")
}
