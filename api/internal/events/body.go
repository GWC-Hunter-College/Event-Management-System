package events

import (
	"math"
	"slices"
	"time"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
)

// body is what creating and updating an event take. The rules for each field are in
// api/endpoints/club-events.md.
type body struct {
	Event struct {
		Title     web.Field[string] `json:"title"`
		Location  web.Field[string] `json:"location"`
		RSVPLink  web.Field[string] `json:"rsvpLink"`
		StartDate web.Field[string] `json:"startDate"`
		EndDate   web.Field[string] `json:"endDate"`
		Timezone  web.Field[string] `json:"timezone"`
	} `json:"event"`
	Description web.Field[string] `json:"description"`
	Status      web.Field[string] `json:"status"`
	Associates  web.Field[[]int]  `json:"associates"`
}

const (
	maxLine        = 255       // characters in a VARCHAR(255) column
	maxDescription = 65535 / 4 // a TEXT column has 65,535 bytes, and a character takes up to 4
)

// apply puts the fields that were sent into an event, and returns what's wrong with the
// result. Which statuses are allowed is for the caller to check.
func (b body) apply(event *Version) web.Problems {
	var problems web.Problems

	text := func(dest **string, field web.Field[string], name string, limit int) {
		if value, sent := web.ReadText(field, name, limit, &problems); sent {
			*dest = value
		}
	}
	text(&event.Title, b.Event.Title, "event.title", maxLine)
	text(&event.Location, b.Event.Location, "event.location", maxLine)
	text(&event.RSVPLink, b.Event.RSVPLink, "event.rsvpLink", maxLine)
	text(&event.Description, b.Description, "description", maxDescription)
	if b.Event.RSVPLink.Sent() {
		problems.CheckLink(event.RSVPLink, "event.rsvpLink")
	}

	moment := func(dest *time.Time, field web.Field[string], name string) {
		if value, sent := field.Read(name, &problems); sent {
			at, err := time.Parse(time.RFC3339, value)
			*dest = at.UTC().Truncate(time.Second) // the columns hold no fractions
			problems.Check(err == nil && storable(*dest), name, "must be a timestamp with an offset, such as 2026-10-01T13:00:00Z")
		}
	}
	moment(&event.StartDate, b.Event.StartDate, "event.startDate")
	moment(&event.EndDate, b.Event.EndDate, "event.endDate")

	if zone, sent := b.Event.Timezone.Read("event.timezone", &problems); sent {
		// LoadLocation takes "" and "Local" too, but no browser does.
		_, err := time.LoadLocation(zone)
		problems.Check(err == nil && zone != "" && zone != "Local", "event.timezone", "must be an IANA time zone, such as America/New_York")
		event.Timezone = zone
	}
	if status, sent := b.Status.Read("status", &problems); sent {
		event.Status = status
	}
	if clubs, sent := b.Associates.Read("associates", &problems); sent {
		event.Associates = []int{}
		for _, club := range clubs {
			problems.Check(club > 0 && club <= math.MaxInt32, "associates", "must be a list of club ids")
			if event.OwnerID == nil || club != *event.OwnerID {
				event.Associates = append(event.Associates, club)
			}
		}
		slices.Sort(event.Associates)
		event.Associates = slices.Compact(event.Associates)
	}

	problems.Check(event.Title != nil, "event.title", "is required")
	problems.Check(event.Location != nil || event.Status == "draft", "event.location", "is required, except for a draft")
	problems.Check(!event.StartDate.IsZero(), "event.startDate", "is required")
	problems.Check(!event.EndDate.IsZero(), "event.endDate", "is required")
	if b.Event.StartDate.Sent() || b.Event.EndDate.Sent() {
		problems.Check(event.EndDate.After(event.StartDate), "event.endDate", "must be after startDate")
	}
	return problems
}
