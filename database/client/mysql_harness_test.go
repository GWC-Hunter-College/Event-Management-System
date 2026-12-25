package client

// The harness for the integration tests, the mysql_*_test.go files. They run the
// module's own loader, client and transaction helper against a real MySQL server.
// The databases come from the dbtest package.
// See "Running the tests" in database/README.md.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/GWC-Hunter-College/Event-Management-System/database/dbtest"
)

// loadTime is when the tests' seed is loaded, and "now" for every test that doesn't
// move the clock.
var loadTime = dbtest.LoadTime

// day returns the time of day hh:mm, days after the day the seed is loaded.
func day(days, hour, minute int) time.Time { return dbtest.Day(days, hour, minute) }

// testDB is one test's own database, seen through a Client whose clock is fixed.
type testDB struct {
	*testing.T
	runner
	client *Client
	config mysql.Config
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
	return wrap(t, dbtest.Empty(t, now))
}

// newDB creates a database with the schema and the seed, loaded at loadTime.
func newDB(t *testing.T) *testDB {
	t.Helper()
	return wrap(t, dbtest.Seeded(t))
}

func wrap(t *testing.T, config mysql.Config) *testDB {
	t.Helper()
	db := &testDB{T: t, config: config, client: connect(t, config), runner: runner{ran: &ranFiles{paths: map[string]bool{}}}}
	db.runner = db.runs(context.Background(), db.client)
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

// at returns the same database with the clock moved to now.
func (db *testDB) at(now time.Time) *testDB {
	db.Helper()
	moved := wrap(db.T, dbtest.At(db.config, now))
	moved.ran = db.ran
	moved.runner = moved.runs(context.Background(), moved.client)
	return moved
}

// tx runs statements in one real transaction, through the client's own helper: it
// commits when run returns nil, and rolls back otherwise. A deadlock is a failure here,
// where the helper would have run it again.
func (db *testDB) tx(run func(tx runner) error) error {
	ctx, ran := context.Background(), false
	return db.client.WithTx(ctx, func(tx *Tx) error {
		if ran {
			return errors.New("the transaction deadlocked")
		}
		ran = true
		return run(db.runs(ctx, tx))
	})
}

// runs records which query files conn runs.
func (db *testDB) runs(ctx context.Context, conn Runner) runner {
	return runner{
		ran: db.ran,
		exec: func(query Query) (int64, int64, error) {
			db.ran.add(query.Filepath)
			return counts(conn.Exec(ctx, query))
		},
		get: func(dest any, query Query) error {
			db.ran.add(query.Filepath)
			return conn.Get(ctx, dest, query)
		},
		choose: func(dest any, query Query) error {
			db.ran.add(query.Filepath)
			return conn.Select(ctx, dest, query)
		},
	}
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

func (db *testDB) migrateUp()   { db.Helper(); dbtest.MigrateUp(db, db.client.conn.DB) }
func (db *testDB) migrateDown() { db.Helper(); dbtest.MigrateDown(db, db.client.conn.DB) }
func (db *testDB) seed()        { db.Helper(); dbtest.Seed(db, db.client.conn.DB) }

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
