package web_test

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
)

func TestIDs(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	mux.Handle("GET /clubs/{clubId}", web.Handle(log, func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.ID(r, "clubId")
		if err != nil {
			return err
		}
		return web.JSON(w, id)
	}))
	mux.Handle("GET /notifications/{notificationId}", web.Handle(log, func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.BigID(r, "notificationId")
		if err != nil {
			return err
		}
		return web.JSON(w, id)
	}))
	refused := func(name string) string { return fmt.Sprintf(`{"error":"%s must be a positive integer"}`, name) }
	for _, test := range []struct {
		path   string
		status int
		body   string
	}{
		{"/clubs/7", 200, "7"},
		{"/clubs/2147483647", 200, "2147483647"}, // the highest INT
		{"/clubs/2147483648", 400, refused("clubId")},
		{"/clubs/0", 400, refused("clubId")},
		{"/clubs/-1", 400, refused("clubId")},
		{"/clubs/seven", 400, refused("clubId")},
		{"/notifications/7", 200, "7"},
		{"/notifications/9223372036854775807", 200, "9223372036854775807"}, // the highest BIGINT
		{"/notifications/9223372036854775808", 400, refused("notificationId")},
		{"/notifications/0", 400, refused("notificationId")},
		{"/notifications/7.5", 400, refused("notificationId")},
	} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest("GET", test.path, nil))
		if got := response.Body.String(); response.Code != test.status || got != test.body+"\n" {
			t.Errorf("GET %s = %d %s, want %d %s", test.path, response.Code, got, test.status, test.body)
		}
	}
}
