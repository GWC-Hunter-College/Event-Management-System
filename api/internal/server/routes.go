package server

import (
	"net/http"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/clubs"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/events"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/images"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/me"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/memberships"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/notifications"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
)

// route is one endpoint. Its pattern is a method and a path, as net/http's ServeMux
// takes them.
type route struct {
	pattern string
	handler web.Handler
}

// routes is every endpoint the API serves. The contracts are in api/endpoints/.
func routes(deps Deps) []route {
	signedIn := auth.Gate{Tokens: deps.Tokens, DB: deps.DB}.SignedIn
	clubs := clubs.Endpoints{DB: deps.DB, Files: deps.Files}
	events := events.Endpoints{DB: deps.DB, Files: deps.Files}
	images := images.Endpoints{DB: deps.DB, Files: deps.Files}
	me := me.Endpoints{DB: deps.DB, Files: deps.Files}
	memberships := memberships.Endpoints{DB: deps.DB}
	notifications := notifications.Endpoints{DB: deps.DB, Files: deps.Files}
	return []route{
		{"GET /health", health},

		{"GET /me", signedIn(me.Get)},
		{"GET /me/clubs", signedIn(me.Clubs)},
		{"GET /me/events", signedIn(me.Events)},
		{"GET /me/notifications", signedIn(notifications.List)},
		{"GET /me/notifications/unread-count", signedIn(notifications.UnreadCount)},
		{"PATCH /me/notifications/{notificationId}", signedIn(notifications.Mark)},
		{"POST /me/notifications/read-all", signedIn(notifications.MarkAll)},

		{"GET /clubs", clubs.List},
		{"POST /clubs", signedIn(clubs.Create)},
		{"GET /clubs/{clubId}", clubs.Get},
		{"POST /clubs/{clubId}/thumbnails", signedIn(images.SignLogo)},
		{"POST /clubs/{clubId}/thumbnails/confirm", signedIn(images.ConfirmLogo)},
		{"GET /clubs/{clubId}/events", events.ListForClub},
		{"POST /clubs/{clubId}/events", signedIn(events.Create)},
		{"GET /clubs/{clubId}/events/drafts", signedIn(events.Drafts)},
		{"POST /clubs/{clubId}/members/me", signedIn(memberships.Join)},
		{"DELETE /clubs/{clubId}/members/me", signedIn(memberships.Leave)},

		{"GET /events", events.List},
		{"GET /events/{eventId}", events.Get},
		{"GET /auth/events/{eventId}", signedIn(events.GetForManager)},
		{"PATCH /auth/events/{eventId}", signedIn(events.Update)},
		{"POST /auth/events/{eventId}/thumbnails", signedIn(images.SignFlyer)},
		{"POST /clubs/{clubId}/events/{eventId}/thumbnails/confirm", signedIn(images.ConfirmFlyer)},
	}
}

// health says that the server is up. It checks nothing else, so a slow database doesn't
// get a healthy server restarted.
func health(w http.ResponseWriter, _ *http.Request) error {
	return web.JSON(w, map[string]string{"greeting": "Server running"})
}
