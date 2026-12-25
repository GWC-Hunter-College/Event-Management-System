package clubs_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/apitest"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
)

// created is the answer to creating a club. The seed's last club is 9.
func created(id int) string {
	return fmt.Sprintf(`{"message": "Successfully inserted club into database", "clubId": %d}`, id)
}

func TestCreate(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)

	// A student that the database has never seen: anyone signed in can create a club. The
	// topics keep their order. An id, a logo and anything else that's sent is ignored.
	api.Send(apitest.Newcomer, "POST", "/clubs", `{
		"club": {
			"id": 2, "name": "  Chess Club ", "description": "Casual games every Friday.\nAll levels.",
			"website_url": "https://chess.example.org/hunter", "thumbnailUrl": "https://example.org/a.png", "verified": true
		},
		"tags": ["women in stem", "arts", "community"], "logo": "blob:abc"
	}`).Want(200, created(10))
	api.Get("", "/clubs/10").Want(200, `{
		"message": "Successfully fetched club 10",
		"club": {
			"id": 10, "name": "Chess Club", "website_url": "https://chess.example.org/hunter",
			"description": "Casual games every Friday.\nAll levels.",
			"tags": ["women in stem", "arts", "community"], "memberCount": 1, "verified": false
		}
	}`)

	// They own it at once, so they can post an event. It isn't verified, so the public list
	// leaves it out by default.
	api.Get(apitest.Newcomer, "/me/clubs").Want(200, `{
		"message": "Successfully fetched student 00000000-0000-0000-0000-000000000000",
		"clubs": [{"id": 10, "name": "Chess Club", "role": "owner", "verified": false}]
	}`)
	api.Send(apitest.Newcomer, "POST", "/clubs/10/events", `{
		"event": {"title": "Blitz", "startDate": "2026-11-01T22:00:00Z", "endDate": "2026-11-01T23:00:00Z"}
	}`).Want(200, `{"message": "Successfully inserted event into database", "eventId": 12}`)
	if ids, want := api.Get("", "/clubs").IDs("clubs"), []int{apitest.GWC, apitest.HunterCS, apitest.Math, apitest.Robotics}; !reflect.DeepEqual(ids, want) {
		t.Errorf("verified clubs = %v, want %v", ids, want)
	}
	if ids := api.Get("", "/clubs?verified=all").IDs("clubs"); len(ids) != 10 {
		t.Errorf("all clubs = %v, want 10", ids)
	}
	api.WantHistory(audit.Club, 10, `{
		"action": "created", "label": "Chess Club", "actor": "00000000-0000-0000-0000-000000000000", "role": "owner", "clubs": [10], "old": null,
		"new": {
			"name": "Chess Club", "description": "Casual games every Friday.\nAll levels.",
			"websiteUrl": "https://chess.example.org/hunter", "tags": ["women in stem", "arts", "community"]
		}
	}`)

	// Only the name is needed. Someone who's already in other clubs can create one too.
	api.Send(apitest.Kelly, "POST", "/clubs", `{"club": {"name": "Film Club", "description": " ", "website_url": null}, "tags": null}`).Want(200, created(11))
	api.Get("", "/clubs/11").Want(200, `{
		"message": "Successfully fetched club 11",
		"club": {"id": 11, "name": "Film Club", "description": null, "website_url": null, "tags": [], "memberCount": 1, "verified": false}
	}`)
	api.WantHistory(audit.Club, 11, `{
		"action": "created", "label": "Film Club", "actor": "11111111-1111-1111-1111-111111111111", "role": "owner", "clubs": [11],
		"old": null, "new": {"name": "Film Club", "tags": []}
	}`)
}

func TestCreateTakenName(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	create := func(name string) apitest.Response {
		return api.Send(apitest.Kelly, "POST", "/clubs", fmt.Sprintf(`{"club": {"name": "%s"}}`, name))
	}
	// Math Club is in the seed. Case and accents don't make a name different.
	create("Math Club").WantError(409, "There's already a club called Math Club")
	create("máth CLUB").WantError(409, "There's already a club called máth CLUB")

	// Of several at the same moment, one gets the name.
	got := apitest.AtOnce(10, func(int) apitest.Response { return create("Chess Club") })
	if want := map[int]int{200: 1, 409: 9}; !reflect.DeepEqual(got, want) {
		t.Errorf("statuses = %v, want %v", got, want)
	}
}

func TestCreateRefusals(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	create := func(body string) apitest.Response { return api.Send(apitest.Kelly, "POST", "/clubs", body) }
	tags := func(tags string) apitest.Response {
		return create(`{"club": {"name": "Chess Club"}, "tags": ` + tags + `}`)
	}

	api.Send("", "POST", "/clubs", `{"club": {"name": "Chess Club"}}`).WantError(401, "Missing or invalid token")
	create(``).WantError(400, "The body must be a JSON object")
	create(`{}`).WantInvalid("club.name", "is required")
	create(`{"club": {"name": " "}}`).WantInvalid("club.name", "is required")
	create(`{
		"club": {"name": 5, "website_url": "javascript:alert(1)", "description": ["a"]}, "tags": "arts"
	}`).WantInvalid(
		"club.name", "has the wrong type",
		"club.description", "has the wrong type",
		"tags", "has the wrong type",
		"club.website_url", "must be a link that starts with http:// or https://",
	)

	tags(`["Technology"]`).WantInvalid("tags", `there's no topic called "Technology"`)
	tags(`["arts", "chess"]`).WantInvalid("tags", `there's no topic called "chess"`)
	tags(`["arts", null]`).WantInvalid("tags", `there's no topic called ""`)
	long := strings.Repeat("x", 41)
	tags(`["`+long+`"]`).WantInvalid("tags", `there's no topic called "`+long+`"`)
	tags(`["arts", "career", "arts"]`).WantInvalid("tags", "has a topic twice")
	tags(`["technology", "arts", "community", "career"]`).WantInvalid("tags", "must be at most 3 topics")
	tags(`["`+strings.Repeat(`x","`, 100_000)+`"]`).WantInvalid("tags", "must be at most 3 topics")

	// None of them left a club behind.
	if ids := api.Get("", "/clubs?verified=all").IDs("clubs"); len(ids) != 9 {
		t.Errorf("clubs = %v, want the seed's 9", ids)
	}
}

// The longest texts the columns hold, in characters that take 4 bytes each.
func TestCreateLimits(t *testing.T) {
	t.Parallel()
	api := apitest.New(t)
	create := func(name, website, description int) apitest.Response {
		return api.Send(apitest.Kelly, "POST", "/clubs", fmt.Sprintf(`{"club": {"name": "%s", "website_url": "https://a.org/%s", "description": "%s"}}`,
			strings.Repeat("🎉", name), strings.Repeat("a", website-len("https://a.org/")), strings.Repeat("🎉", description)))
	}
	create(256, 256, 16384).WantInvalid(
		"club.name", "must be at most 255 characters",
		"club.website_url", "must be at most 255 characters",
		"club.description", "must be at most 16383 characters",
	)
	create(255, 255, 16383).Want(200, created(10))
	var got struct {
		Club struct {
			Name        string
			Website     string `json:"website_url"`
			Description string
		}
	}
	api.Get("", "/clubs/10").Read(&got)
	if got.Club.Name != strings.Repeat("🎉", 255) || len(got.Club.Website) != 255 || got.Club.Description != strings.Repeat("🎉", 16383) {
		t.Errorf("stored %d, %d and %d bytes", len(got.Club.Name), len(got.Club.Website), len(got.Club.Description))
	}
}
