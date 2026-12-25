package apitest

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/server"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
	"github.com/GWC-Hunter-College/Event-Management-System/database/dbtest"
)

// API is the whole server, listening on a real port, with its own MySQL database. The
// database has the seed, and its clock stands at dbtest.LoadTime. Only Cognito and S3
// are stand-ins.
type API struct {
	testing.TB
	URL     string
	Cognito *Cognito
	Files   *Files
	DB      *client.Client // the server's own
	SQL     *sql.DB        // to set up a test, or to see what a request changed
}

// New starts a server for this test alone. Without a MySQL server, it skips the test.
func New(t testing.TB) *API {
	t.Helper()
	config := dbtest.Seeded(t)
	db, err := client.Open(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.LimitPool(10, time.Minute) // like the real server, or a busy test could use up MySQL's connections
	connector, err := mysql.NewConnector(&config)
	if err != nil {
		t.Fatal(err)
	}
	direct := sql.OpenDB(connector)
	t.Cleanup(func() { direct.Close() })

	a := &API{TB: t, Cognito: NewCognito(t), Files: &Files{}, DB: db, SQL: direct}
	server := httptest.NewServer(server.New(server.Deps{
		DB:             db,
		Tokens:         auth.NewCognito(a.Cognito.Issuer, a.Cognito.ClientID),
		Files:          a.Files,
		AllowedOrigins: []string{"*"},
		// A fault shows up in the test's output, where a 500 alone would say nothing.
		Log: slog.New(slog.NewTextHandler(testLog{t}, &slog.HandlerOptions{Level: slog.LevelWarn})),
	}))
	t.Cleanup(server.Close)
	a.URL = server.URL
	return a
}

type testLog struct{ testing.TB }

func (l testLog) Write(line []byte) (int, error) {
	l.Logf("the server logged: %s", bytes.TrimSpace(line))
	return len(line), nil
}

// Run executes SQL straight on the database.
func (a *API) Run(statement string, args ...any) {
	a.Helper()
	if _, err := a.SQL.Exec(statement, args...); err != nil {
		a.Fatalf("%s: %v", statement, err)
	}
}

// WantHistory checks the entries that a club or an event has in the edit history, oldest
// first. Each is a JSON object: action, label, actor, role, clubs, old and new.
func (a *API) WantHistory(entity string, id int, want ...string) {
	a.Helper()
	rows, err := a.SQL.Query(`SELECT JSON_OBJECT('action', action, 'label', entity_label, 'actor', fk_actor_id, 'role', actor_role,
		'clubs', club_ids, 'old', old_values, 'new', new_values) FROM audit_log WHERE entity_type = ? AND entity_id = ? ORDER BY id`, entity, id)
	if err != nil {
		a.Fatal(err)
	}
	defer rows.Close()
	got := []any{}
	for rows.Next() {
		var entry string
		if err := rows.Scan(&entry); err != nil {
			a.Fatal(err)
		}
		got = append(got, parse(a, entry))
	}
	if err := rows.Err(); err != nil {
		a.Fatal(err)
	}
	expected := []any{}
	for _, entry := range want {
		expected = append(expected, parse(a, entry))
	}
	if !reflect.DeepEqual(got, expected) {
		a.Errorf("the history of %s %d\n got %s\nwant %s", entity, id, indent(got), indent(expected))
	}
}

// With returns a JSON object with some fields replaced or added, for an expected answer
// that's nearly the same as another.
func (a *API) With(object, fields string) string {
	a.Helper()
	changed := map[string]any{}
	for _, text := range []string{object, fields} {
		// Reading a second object into a map keeps what the first one had.
		if err := json.Unmarshal([]byte(text), &changed); err != nil {
			a.Fatalf("not a JSON object: %v\n%s", err, text)
		}
	}
	return indent(changed)
}

func parse(t testing.TB, text string) (value any) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, text)
	}
	return value
}

// WantRefusal checks the error that a permission check returned: its status and message,
// or "" for none.
func WantRefusal(t testing.TB, what string, err error, want string) {
	t.Helper()
	got := ""
	var refusal *web.Error
	if errors.As(err, &refusal) {
		got = refusal.Error()
	} else if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if got != want {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

// Response is what the server answered, and what it was asked.
type Response struct {
	testing.TB
	Request string
	Status  int
	Header  http.Header
	Body    string
}

// Get sends a GET request from a student, or from someone who isn't signed in when the
// student is "".
func (a *API) Get(student, path string) Response {
	a.Helper()
	return a.Send(student, "GET", path, "")
}

// Send sends a request with a JSON body, or with none when body is "".
func (a *API) Send(student, method, path, body string) Response {
	a.Helper()
	header := http.Header{}
	if student != "" {
		header.Set("Authorization", "Bearer "+a.Cognito.Sign(a, a.Cognito.AccessClaims(student), nil))
	}
	return a.SendWith(header, method, path, body)
}

// SendWith sends a request with exactly these headers.
func (a *API) SendWith(header http.Header, method, path, body string) Response {
	a.Helper()
	request, err := http.NewRequestWithContext(context.Background(), method, a.URL+path, strings.NewReader(body))
	if err != nil {
		a.Fatal(err)
	}
	request.Header = header
	if body != "" {
		header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		a.Fatal(err)
	}
	defer response.Body.Close()
	got, err := io.ReadAll(response.Body)
	if err != nil {
		a.Fatal(err)
	}
	return Response{a.TB, method + " " + path, response.StatusCode, response.Header, string(got)}
}

// AtOnce sends n requests at the same moment, and counts how many got each status.
func AtOnce(n int, send func(i int) Response) map[int]int {
	statuses := make(chan int, n)
	for i := range n {
		go func() { statuses <- send(i).Status }()
	}
	count := map[int]int{}
	for range n {
		count[<-statuses]++
	}
	return count
}

// Want checks the status, and that the body holds the same JSON as body.
func (r Response) Want(status int, body string) {
	r.Helper()
	want := parse(r, body)
	var got any
	if err := json.Unmarshal([]byte(r.Body), &got); err != nil {
		r.Errorf("%s = %d, not JSON: %s", r.Request, r.Status, r.Body)
		return
	}
	if r.Status != status || !reflect.DeepEqual(got, want) {
		r.Errorf("%s\n got %d %s\nwant %d %s", r.Request, r.Status, indent(got), status, indent(want))
	}
}

// WantError checks a refusal: its status and its message.
func (r Response) WantError(status int, message string) {
	r.Helper()
	body, err := json.Marshal(map[string]string{"error": message})
	if err != nil {
		r.Fatal(err)
	}
	r.Want(status, string(body))
}

// WantInvalid checks a refusal that says what's wrong with each field: a field's name,
// then its message, then the next field's name, and so on.
func (r Response) WantInvalid(fields ...string) {
	r.Helper()
	problems := []web.FieldError{}
	for i := 0; i < len(fields); i += 2 {
		problems = append(problems, web.FieldError{Field: fields[i], Message: fields[i+1]})
	}
	body, err := json.Marshal(map[string]any{"error": "Validation failed", "errors": problems})
	if err != nil {
		r.Fatal(err)
	}
	r.Want(http.StatusBadRequest, string(body))
}

// Read reads the body of a successful response into dest.
func (r Response) Read(dest any) {
	r.Helper()
	if r.Status != http.StatusOK {
		r.Fatalf("%s = %d %s, want 200", r.Request, r.Status, r.Body)
	}
	if err := json.Unmarshal([]byte(r.Body), dest); err != nil {
		r.Fatalf("%s: %v in %s", r.Request, err, r.Body)
	}
}

// IDs returns the ids in a list response, in order. name is the list's name: "events".
func (r Response) IDs(name string) []int {
	r.Helper()
	var body map[string]json.RawMessage
	r.Read(&body)
	var items []struct{ ID int }
	if err := json.Unmarshal(body[name], &items); err != nil {
		r.Fatalf("%s: %v in %s", r.Request, err, r.Body)
	}
	ids := []int{}
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}

func indent(value any) string {
	text, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err.Error()
	}
	return string(text)
}
