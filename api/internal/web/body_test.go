package web_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
)

// send posts a body to an endpoint, and returns the status and the answer.
func send(t *testing.T, endpoint web.Handler, body string) (int, string) {
	t.Helper()
	server := httptest.NewServer(web.Handle(slog.New(slog.NewTextHandler(io.Discard, nil)), endpoint))
	defer server.Close()
	response, err := http.Post(server.URL, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, strings.TrimSpace(string(answer))
}

func TestReadJSON(t *testing.T) {
	const malformed = `{"error":"The body must be a JSON object"}`
	for name, test := range map[string]struct {
		body   string
		status int
		want   string
	}{
		"a field it knows":           {` {"count": 3} `, 200, `{"count":3}`},
		"only fields it doesn't":     {`{"flyer": "blob:x", "event": {"tags": []}}`, 200, `{"count":0}`},
		"no body":                    {``, 400, malformed},
		"not JSON":                   {`count=3`, 400, malformed},
		"JSON that stops early":      {`{"count": 3`, 400, malformed},
		"a list":                     {`[]`, 400, malformed},
		"two objects":                {`{"count": 3} {"count": 4}`, 400, `{"error":"The body must be one JSON object"}`},
		"text where an object goes":  {`{"event": "Party"}`, 400, `{"error":"Validation failed","errors":[{"field":"event","message":"has the wrong type"}]}`},
		"more than a megabyte":       {`{"flyer": "` + strings.Repeat("x", 1<<20) + `"}`, 413, `{"error":"The body is too large"}`},
		"a wrong type, left to Read": {`{"event": {"title": 5}, "count": 3}`, 200, `{"count":3}`},
	} {
		t.Run(name, func(t *testing.T) {
			status, got := send(t, func(w http.ResponseWriter, r *http.Request) error {
				var body struct {
					Event struct {
						Title web.Field[string] `json:"title"`
					} `json:"event"`
					Count int `json:"count"`
				}
				if err := web.ReadJSON(w, r, &body); err != nil {
					return err
				}
				return web.JSON(w, map[string]int{"count": body.Count})
			}, test.body)
			if status != test.status || got != test.want {
				t.Errorf("got %d %s\nwant %d %s", status, got, test.status, test.want)
			}
		})
	}
}

// An update of something that has a title, a link and a club, the way a PATCH does it.
func TestFields(t *testing.T) {
	update := func(w http.ResponseWriter, r *http.Request) error {
		var body struct {
			Title web.Field[string] `json:"title"`
			Link  web.Field[string] `json:"link"`
			Clubs web.Field[[]int]  `json:"clubs"`
		}
		if err := web.ReadJSON(w, r, &body); err != nil {
			return err
		}
		title, link, clubs := "Party", "https://example.org/", []int{2}
		saved := struct {
			Title *string `json:"title"`
			Link  *string `json:"link"`
			Clubs []int   `json:"clubs"`
		}{&title, &link, clubs}
		var problems web.Problems
		if title, sent := web.ReadText(body.Title, "title", 5, &problems); sent {
			saved.Title = title
		}
		if link, sent := web.ReadText(body.Link, "link", 50, &problems); sent {
			saved.Link = link
		}
		if clubs, sent := body.Clubs.Read("clubs", &problems); sent {
			saved.Clubs = clubs
		}
		problems.Check(saved.Title != nil, "title", "is required")
		problems.CheckLink(saved.Link, "link")
		if err := problems.Err(); err != nil {
			return err
		}
		return web.JSON(w, saved)
	}
	const unchanged = `{"title":"Party","link":"https://example.org/","clubs":[2]}`
	const badLink = `{"field":"link","message":"must be a link that starts with http:// or https://"}`
	for body, want := range map[string]string{
		// What isn't sent stays.
		`{}`:                   unchanged,
		`{"title": " Gala\n"}`: `{"title":"Gala","link":"https://example.org/","clubs":[2]}`,
		// Null and blank text empty a field.
		`{"link": null, "clubs": null}`: `{"title":"Party","link":null,"clubs":null}`,
		`{"link": " ", "clubs": []}`:    `{"title":"Party","link":null,"clubs":[]}`,
		`{"title": null}`:               `{"field":"title","message":"is required"}`,
		`{"title": " "}`:                `{"field":"title","message":"is required"}`,
		// Five characters, but ten bytes.
		`{"title": "ñandú"}`:  `{"title":"ñandú","link":"https://example.org/","clubs":[2]}`,
		`{"title": "ñandús"}`: `{"field":"title","message":"must be at most 5 characters"}`,

		`{"link": "http://example.org"}`:          `{"title":"Party","link":"http://example.org","clubs":[2]}`,
		`{"link": "HTTPS://example.org/a?b=c#d"}`: `{"title":"Party","link":"HTTPS://example.org/a?b=c#d","clubs":[2]}`,
		`{"link": "javascript:alert(1)"}`:         badLink,
		`{"link": "java\nscript:alert(1)"}`:       badLink, // browsers drop the line break
		`{"link": "example.org/party"}`:           badLink,
		`{"link": "//example.org/party"}`:         badLink,
		`{"link": "https:///party"}`:              badLink,
		`{"link": "ftp://example.org/party"}`:     badLink,

		// Everything that's wrong, once each.
		`{"title": 5, "link": {}, "clubs": [1, "2"]}`: `{"field":"title","message":"has the wrong type"},{"field":"link","message":"has the wrong type"},{"field":"clubs","message":"has the wrong type"}`,
		`{"title": "", "link": "x", "clubs": 2}`:      `{"field":"clubs","message":"has the wrong type"},{"field":"title","message":"is required"},` + badLink,
	} {
		wantStatus := 200
		if strings.HasPrefix(want, `{"field"`) {
			wantStatus, want = 400, `{"error":"Validation failed","errors":[`+want+`]}`
		}
		if status, got := send(t, update, body); status != wantStatus || got != want {
			t.Errorf("%s\n got %d %s\nwant %d %s", body, status, got, wantStatus, want)
		}
	}
}
