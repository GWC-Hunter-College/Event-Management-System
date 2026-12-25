package clubs

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"unicode/utf8"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/audit"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

const (
	maxTags  = 3  // topics that a club can have
	maxTopic = 40 // characters in the topics table's column
)

// Create is POST /clubs. Any signed-in student can create a club, and becomes its owner:
// decision 13 in api/README.md. Nobody has verified it yet, so the public lists leave it
// out by default.
func (e Endpoints) Create(w http.ResponseWriter, r *http.Request, caller auth.Caller) error {
	var body struct {
		Club struct {
			Name        web.Field[string] `json:"name"`
			WebsiteURL  web.Field[string] `json:"website_url"`
			Description web.Field[string] `json:"description"`
		} `json:"club"`
		Tags web.Field[[]string] `json:"tags"`
	}
	if err := web.ReadJSON(w, r, &body); err != nil {
		return err
	}
	var problems web.Problems
	var club Version
	name, _ := web.ReadText(body.Club.Name, "club.name", web.MaxLine, &problems)
	club.WebsiteURL, _ = web.ReadText(body.Club.WebsiteURL, "club.website_url", web.MaxLine, &problems)
	club.Description, _ = web.ReadText(body.Club.Description, "club.description", web.MaxText, &problems)
	tags, _ := body.Tags.Read("tags", &problems)
	club.Tags = append([]string{}, tags...) // never nil

	problems.Check(name != nil, "club.name", "is required")
	problems.CheckLink(club.WebsiteURL, "club.website_url")
	if len(tags) > maxTags {
		problems.Check(false, "tags", fmt.Sprintf("must be at most %d topics", maxTags))
		tags = nil
	}
	for i, tag := range tags {
		problems.Check(!slices.Contains(tags[:i], tag), "tags", "has a topic twice")
		problems.Check(utf8.RuneCountInString(tag) <= maxTopic, "tags", noTopic(tag))
	}
	if err := problems.Err(); err != nil {
		return err
	}
	club.Name = *name

	ctx := r.Context()
	err := e.DB.WithTx(ctx, func(tx *client.Tx) error { return insert(ctx, tx, &club, caller.ID) })
	if err != nil {
		return err
	}
	return web.JSON(w, struct {
		Message string `json:"message"`
		ClubID  int    `json:"clubId"`
	}{"Successfully inserted club into database", club.ID})
}

func noTopic(tag string) string { return fmt.Sprintf("there's no topic called %q", tag) }

// insert stores a new club with its details, its owner and its topics, and sets its id.
func insert(ctx context.Context, tx *client.Tx, club *Version, owner string) error {
	added, err := tx.Exec(ctx, client.NewQuery("clubs/create/INSERT_club.sql", club.Name))
	if client.Violates(err, "uq_clubs_name") {
		return web.Conflict("There's already a club called %s", club.Name)
	}
	if err != nil {
		return err
	}
	id, err := added.LastInsertId()
	if err != nil {
		return err
	}
	club.ID = int(id)
	if _, err := tx.Exec(ctx, client.NewQuery("clubs/create/INSERT_club_info.sql", id, club.WebsiteURL, club.Description)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, client.NewQuery("clubs/create/INSERT_club_owner.sql", owner, id)); err != nil {
		return err
	}
	for i, tag := range club.Tags {
		_, err := tx.Exec(ctx, client.NewQuery("clubs/tags/replace/INSERT_club_tag.sql", id, i+1, tag))
		if client.Violates(err, "fk_club_tags_topic") {
			return web.Invalid(web.FieldError{Field: "tags", Message: noTopic(tag)})
		}
		if err != nil {
			return err
		}
	}
	return Record(ctx, tx, owner, audit.Created, nil, *club)
}
