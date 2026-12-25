package notifications

// The types of notification. They're saved in the database and sent to the frontends, so
// they never change.
const announcementPosted = "announcement.posted"

// Link is what a notification opens. It isn't a URL, because each frontend has its own.
type Link struct {
	Kind string `json:"kind"` // announcement
	ID   int    `json:"id"`
}

// describe says what a notification tells the student, and what it opens. known is false
// for a type that this version of the API doesn't have.
func (row row) describe() (text string, link Link, known bool) {
	switch row.Type {
	case announcementPosted:
		return row.ClubName + " posted: " + row.AnnouncementTitle, Link{Kind: "announcement", ID: row.AnnouncementID}, true
	}
	return "", Link{}, false
}
