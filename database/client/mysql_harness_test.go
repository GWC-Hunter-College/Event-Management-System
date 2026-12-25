package client

// The harness for the integration tests, the mysql_*_test.go files. They run the
// module's own loader, client and transaction helper against a real MySQL server.
// See "Running the tests" in database/README.md.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/GWC-Hunter-College/Event-Management-System/database/queries"
)

const (
	dsnVariable = "EMS_TEST_MYSQL_DSN"

	// testPrefix marks a database as one the tests may create and drop.
	testPrefix = "ems_test_"

	// strictMode is MySQL 8.0's default sql_mode.
	strictMode = "ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION"
)

// loadTime is when the tests' seed is loaded, and "now" for every test that doesn't
// move the clock. Freezing it makes each expected time exact, on any day.
var loadTime = time.Date(2026, time.October, 15, 15, 30, 0, 0, time.UTC)

// day returns the time of day hh:mm, days after the day the seed is loaded.
func day(days, hour, minute int) time.Time {
	return time.Date(loadTime.Year(), loadTime.Month(), loadTime.Day()+days, hour, minute, 0, 0, time.UTC)
}

var testName = regexp.MustCompile(`^` + testPrefix + `[a-z0-9_]+$`)

// checkTestName refuses any database that isn't clearly a test one. Everything that
// creates or drops a database calls it first.
func checkTestName(name string) error {
	if !testName.MatchString(name) {
		return fmt.Errorf("refusing to touch database %q: test databases are named %s…", name, testPrefix)
	}
	return nil
}

// testConfig reads the server from the environment. ok is false when there's no
// server to test against, which is an error in CI so that CI can't pass untested.
func testConfig(getenv func(string) string) (config *mysql.Config, ok bool, err error) {
	dsn := getenv(dsnVariable)
	if dsn == "" {
		if ci := getenv("CI"); ci != "" && ci != "false" {
			return nil, false, fmt.Errorf("%s must be set in CI: the integration tests need a real MySQL server", dsnVariable)
		}
		return nil, false, nil
	}
	config, err = mysql.ParseDSN(dsn)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", dsnVariable, err)
	}
	if config.DBName != "" {
		if err := checkTestName(config.DBName); err != nil {
			return nil, false, fmt.Errorf("%s: %w", dsnVariable, err)
		}
	}
	// The configuration database/README.md documents, and nothing more.
	config.DBName = ""
	config.ParseTime = true
	config.Loc = time.UTC
	if config.Params == nil {
		config.Params = map[string]string{}
	}
	config.Params["time_zone"] = "'+00:00'"
	return config, true, nil
}

// testDB is one test's own database, seen through a Client whose clock is fixed.
type testDB struct {
	*testing.T
	runner
	client *Client
	config mysql.Config
	name   string
}

// runner runs query files, on a pool or inside a transaction, and records which.
type runner struct {
	ran    *ranFiles
	exec   func(Query) (affected, id int64, err error)
	get    func(dest any, query Query) error
	choose func(dest any, query Query) error
}

type ranFiles struct {
	sync.Mutex
	paths map[string]bool
}

func (r *ranFiles) add(path string) {
	r.Lock()
	defer r.Unlock()
	r.paths[path] = true
}

func (r *ranFiles) has(path string) bool {
	r.Lock()
	defer r.Unlock()
	return r.paths[path]
}

// newEmptyDB creates a database for this test alone, and drops it afterwards. The
// clock stands at now, or runs as usual when now is zero.
func newEmptyDB(t *testing.T, now time.Time) *testDB {
	t.Helper()
	config, ok, err := testConfig(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Skipf("no MySQL server: set %s to run the integration tests (see database/README.md)", dsnVariable)
	}
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	name := testPrefix + hex.EncodeToString(suffix)
	server := connect(t, *config)
	manage := func(verb string) {
		t.Helper()
		if err := checkTestName(name); err != nil {
			t.Fatal(err)
		}
		if _, err := server.conn.Exec(verb + " DATABASE `" + name + "`"); err != nil {
			t.Fatal(err)
		}
	}
	// Plain CREATE fails if the name is taken, so only a database made here is dropped.
	manage("CREATE")
	t.Cleanup(func() { manage("DROP") })

	config.DBName = name
	db := (&testDB{T: t, config: *config, name: name, runner: runner{ran: &ranFiles{paths: map[string]bool{}}}}).at(now)

	var session struct {
		Mode string `db:"mode"`
		Zone string `db:"zone"`
	}
	db.rawGet(&session, "SELECT @@session.sql_mode AS mode, @@session.time_zone AS zone")
	if session.Mode != strictMode {
		t.Fatalf("the server's sql_mode is %q, want MySQL 8.0's default %q", session.Mode, strictMode)
	}
	if session.Zone != "+00:00" {
		t.Fatalf("the session time zone is %q, want UTC", session.Zone)
	}
	return db
}

// newDB creates a database with the schema and the seed, loaded at loadTime.
func newDB(t *testing.T) *testDB {
	t.Helper()
	db := newEmptyDB(t, loadTime)
	db.migrateUp()
	db.seed()
	return db
}

func connect(t *testing.T, config mysql.Config) *Client {
	t.Helper()
	client, err := Open(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	return client
}

// at returns the same database with the clock moved to now. MySQL's CURRENT_TIMESTAMP
// and UTC_TIMESTAMP() both follow the session's timestamp variable.
func (db *testDB) at(now time.Time) *testDB {
	db.Helper()
	moved := *db
	moved.config = *db.config.Clone()
	delete(moved.config.Params, "timestamp")
	if !now.IsZero() {
		moved.config.Params["timestamp"] = fmt.Sprint(now.Unix())
	}
	c := connect(db.T, moved.config)
	moved.client = c
	moved.runner = runner{
		ran: db.ran,
		exec: func(query Query) (int64, int64, error) {
			db.ran.add(query.Filepath)
			return counts(c.Exec(context.Background(), query))
		},
		get: func(dest any, query Query) error {
			db.ran.add(query.Filepath)
			return c.Get(context.Background(), dest, query)
		},
		choose: func(dest any, query Query) error {
			db.ran.add(query.Filepath)
			return c.Select(context.Background(), dest, query)
		},
	}
	return &moved
}

// tx runs statements in one real transaction, through the client's own helper: it
// commits when run returns nil, and rolls back otherwise.
func (db *testDB) tx(run func(tx runner) error) error {
	ctx := context.Background()
	return db.client.withTx(ctx, func(tx *sqlx.Tx) error {
		read := func(scan func(context.Context, any, string, ...any) error) func(any, Query) error {
			return func(dest any, query Query) error {
				db.ran.add(query.Filepath)
				statement, err := queries.Load(query.Filepath)
				if err != nil {
					return err
				}
				return scan(ctx, dest, statement, query.Args...)
			}
		}
		return run(runner{
			ran: db.ran,
			exec: func(query Query) (int64, int64, error) {
				db.ran.add(query.Filepath)
				return counts(exec(ctx, tx, query))
			},
			get:    read(tx.GetContext),
			choose: read(tx.SelectContext),
		})
	})
}

func counts(result interface {
	RowsAffected() (int64, error)
	LastInsertId() (int64, error)
}, err error) (affected, id int64, _ error) {
	if err != nil {
		return 0, 0, err
	}
	affected, err = result.RowsAffected()
	if err != nil {
		return 0, 0, err
	}
	id, err = result.LastInsertId()
	return affected, id, err
}

// run executes a statement that must succeed, and returns its affected rows.
func (db *testDB) run(path string, args ...any) int64 {
	db.Helper()
	affected, _, err := db.exec(NewQuery(path, args...))
	if err != nil {
		db.Fatalf("%s: %v", path, err)
	}
	return affected
}

// fails executes a statement that must fail with a MySQL error naming detail.
func (db *testDB) fails(number uint16, detail, path string, args ...any) {
	db.Helper()
	_, _, err := db.exec(NewQuery(path, args...))
	wantMySQLError(db.T, err, number, detail)
}

// read scans a query's first row into dest.
func (db *testDB) read(dest any, path string, args ...any) {
	db.Helper()
	if err := db.get(dest, NewQuery(path, args...)); err != nil {
		db.Fatalf("%s: %v", path, err)
	}
}

// value reads the one column of a query's one row, such as an EXISTS flag.
func (db *testDB) value(path string, args ...any) string {
	db.Helper()
	var got string
	db.read(&got, path, args...)
	return got
}

// raw and rawGet run SQL that isn't a query file, to set up or inspect a test.
func (db *testDB) raw(statement string, args ...any) {
	db.Helper()
	if _, err := db.client.conn.Exec(statement, args...); err != nil {
		db.Fatalf("%s: %v", statement, err)
	}
}

func (db *testDB) rawGet(dest any, statement string, args ...any) {
	db.Helper()
	if err := db.client.conn.Get(dest, statement, args...); err != nil {
		db.Fatalf("%s: %v", statement, err)
	}
}

func (db *testDB) count(from string, args ...any) int {
	db.Helper()
	var n int
	db.rawGet(&n, "SELECT COUNT(*) FROM "+from, args...)
	return n
}

// rawIDs reads one column as strings.
func (db *testDB) rawIDs(statement string, args ...any) []string {
	db.Helper()
	got := []string{}
	if err := db.client.conn.Select(&got, statement, args...); err != nil {
		db.Fatalf("%s: %v", statement, err)
	}
	return got
}

// migrateUp applies every schema file in date order, and migrateDown undoes them.
func (db *testDB) migrateUp() {
	db.Helper()
	for _, path := range db.sqlFiles("schema/*_up.sql") {
		db.apply(path)
	}
}

func (db *testDB) migrateDown() {
	db.Helper()
	paths := db.sqlFiles("schema/*_down.sql")
	slices.Reverse(paths)
	for _, path := range paths {
		db.apply(path)
	}
}

func (db *testDB) seed() {
	db.Helper()
	for _, path := range db.sqlFiles("seed/*.sql") {
		db.apply(path)
	}
}

func (db *testDB) sqlFiles(pattern string) []string {
	db.Helper()
	paths, err := filepath.Glob(filepath.Join("..", "migrations", filepath.FromSlash(pattern)))
	if err != nil || len(paths) == 0 {
		db.Fatalf("no migrations match %s: %v", pattern, err)
	}
	return paths // Glob sorts them, and the names start with the date.
}

// apply splits a file on semicolons, which the files promise a runner can do.
func (db *testDB) apply(path string) {
	db.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		db.Fatal(err)
	}
	for _, statement := range strings.Split(string(content), ";") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := db.client.conn.Exec(statement); err != nil {
			db.Fatalf("%s: %v\n%s", path, err, statement)
		}
	}
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %s\nwant %s", what, show(got), show(want))
	}
}

func show(value any) string {
	if text, err := json.Marshal(value); err == nil {
		return string(text)
	}
	return fmt.Sprintf("%#v", value)
}

// MySQL's error numbers for each kind of refused row.
const (
	errDuplicate  = 1062 // duplicate key
	errNull       = 1048 // NULL in a NOT NULL column
	errEnum       = 1265 // a value the ENUM doesn't have
	errTooLong    = 1406 // data too long for the column
	errReferenced = 1451 // the row is still referenced
	errNoParent   = 1452 // the referenced row doesn't exist
	errCheck      = 3819 // a CHECK constraint
)

func wantMySQLError(t *testing.T, err error, number uint16, detail string) {
	t.Helper()
	var got *mysql.MySQLError
	if !errors.As(err, &got) || got.Number != number || !strings.Contains(got.Message, detail) {
		t.Errorf("error = %v, want MySQL error %d naming %q", err, number, detail)
	}
}

func ptr[T any](value T) *T { return &value }

func TestTestDatabaseNames(t *testing.T) {
	for name, ok := range map[string]bool{
		"ems_test_1f":         true,
		"ems_test_":           false,
		"ems":                 false,
		"STAGING":             false,
		"production_ems_test": false,
		"ems_test_a`; DROP":   false,
		"":                    false,
	} {
		if err := checkTestName(name); (err == nil) != ok {
			t.Errorf("checkTestName(%q) = %v", name, err)
		}
	}
}

func TestTestConfig(t *testing.T) {
	const server = "root:secret@tcp(127.0.0.1:3306)/"
	for name, test := range map[string]struct {
		dsn, ci string
		ok, err bool
	}{
		"no server locally skips":  {"", "", false, false},
		"no server in CI fails":    {"", "true", false, true},
		"a server":                 {server, "true", true, false},
		"a test database":          {server + "ems_test_x", "", true, false},
		"any other database fails": {server + "STAGING", "", false, true},
		"a malformed DSN fails":    {"not a DSN", "", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			_, ok, err := testConfig(func(key string) string {
				return map[string]string{dsnVariable: test.dsn, "CI": test.ci}[key]
			})
			if ok != test.ok || (err != nil) != test.err {
				t.Errorf("ok = %v, err = %v", ok, err)
			}
		})
	}
}
