package client

import (
	"database/sql"
	"errors"
	"io/fs"
	"maps"
	"os"
	"strings"
	"testing"
)

// queryTests has one test for every file under queries/, by path. Each runs on its own
// freshly seeded database. The flows that combine queries are in mysql_transactions_test.go.
var queryTests = func() map[string]func(*testDB) {
	all := map[string]func(*testDB){}
	for _, group := range []map[string]func(*testDB){
		studentQueryTests, authorizationQueryTests, adminQueryTests, clubQueryTests,
		eventQueryTests, announcementQueryTests, imageQueryTests, auditQueryTests, notificationQueryTests,
	} {
		maps.Copy(all, group)
	}
	return all
}()

// TestEveryQueryHasATest fails when a .sql file is added without an integration test.
// It needs no server, so it fails locally too.
func TestEveryQueryHasATest(t *testing.T) {
	onDisk := map[string]bool{}
	err := fs.WalkDir(os.DirFS("../queries"), ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".sql") {
			onDisk[path] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(onDisk) == 0 {
		t.Fatal("found no query files")
	}
	for path := range onDisk {
		if queryTests[path] == nil {
			t.Errorf("%s has no integration test: add one to queryTests", path)
		}
	}
	for path := range queryTests {
		if !onDisk[path] {
			t.Errorf("queryTests has %s, which isn't in queries/", path)
		}
	}
}

func TestQueries(t *testing.T) {
	for path, test := range queryTests {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			db := newDB(t)
			test(db)
			if !t.Failed() && !db.ran.has(path) {
				t.Errorf("the test never ran %s", path)
			}
		})
	}
}

// TestQueriesUnderTheTablesCollation prepares every query on a connection whose collation
// is the tables' own, as the mysql client's is. TestQueries uses the Go driver's default,
// utf8mb4_general_ci. Error 1267 in either means a comparison mixes the two.
func TestQueriesUnderTheTablesCollation(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	config := db.config.Clone()
	config.Collation = "utf8mb4_0900_ai_ci"
	client := connect(t, *config)
	var collation string
	if err := client.conn.Get(&collation, "SELECT @@collation_connection"); err != nil {
		t.Fatal(err)
	}
	equal(t, "connection collation", collation, config.Collation)
	for path := range queryTests {
		statement, err := client.conn.Prepare(mustLoad(t, path))
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		statement.Close()
	}
}

// noRow checks that a query finds nothing, which the API answers with 404.
func (db *testDB) noRow(path string, args ...any) {
	db.Helper()
	row := map[string]any{}
	rows, err := db.client.conn.Queryx(mustLoad(db.T, path), args...)
	if err != nil {
		db.Fatalf("%s: %v", path, err)
	}
	defer rows.Close()
	if rows.Next() {
		_ = rows.MapScan(row)
		db.Errorf("%s%v returned %v, want no row", path, args, row)
	}
	if err := rows.Err(); err != nil && !errors.Is(err, sql.ErrNoRows) {
		db.Error(err)
	}
}
