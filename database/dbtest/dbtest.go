// Package dbtest gives a test its own MySQL database, with the schema and the seed.
// It's for tests only. The database and API tests share it, so there's one place that
// decides which databases a test may create and drop.
//
// See "Running the tests" in database/README.md.
package dbtest

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/GWC-Hunter-College/Event-Management-System/database/migrations"
)

const (
	// DSNVariable names the MySQL server to test against.
	DSNVariable = "EMS_TEST_MYSQL_DSN"

	// prefix marks a database as one the tests may create and drop.
	prefix = "ems_test_"

	// strictMode is MySQL 8.0's default sql_mode.
	strictMode = "ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION"
)

// LoadTime is when the tests' seed is loaded, and "now" for every test that doesn't
// move the clock. Freezing it makes each expected time exact, on any day.
var LoadTime = time.Date(2026, time.October, 15, 15, 30, 0, 0, time.UTC)

// Day returns the time of day hh:mm, days after the day the seed is loaded.
func Day(days, hour, minute int) time.Time {
	return time.Date(LoadTime.Year(), LoadTime.Month(), LoadTime.Day()+days, hour, minute, 0, 0, time.UTC)
}

var testName = regexp.MustCompile(`^` + prefix + `[a-z0-9_]+$`)

// checkName refuses any database that isn't clearly a test one. Everything that creates
// or drops a database calls it first.
func checkName(name string) error {
	if !testName.MatchString(name) {
		return fmt.Errorf("refusing to touch database %q: test databases are named %s…", name, prefix)
	}
	return nil
}

// serverConfig reads the server from the environment. ok is false when there's no
// server to test against, which is an error in CI so that CI can't pass untested.
func serverConfig(getenv func(string) string) (config *mysql.Config, ok bool, err error) {
	dsn := getenv(DSNVariable)
	if dsn == "" {
		if ci := getenv("CI"); ci != "" && ci != "false" {
			return nil, false, fmt.Errorf("%s must be set in CI: the integration tests need a real MySQL server", DSNVariable)
		}
		return nil, false, nil
	}
	config, err = mysql.ParseDSN(dsn)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", DSNVariable, err)
	}
	if config.DBName != "" {
		if err := checkName(config.DBName); err != nil {
			return nil, false, fmt.Errorf("%s: %w", DSNVariable, err)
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

// Empty creates a database for this test alone, and drops it afterwards. The clock
// stands at now, or runs as usual when now is zero. Without a server, it skips the test.
func Empty(t testing.TB, now time.Time) mysql.Config {
	t.Helper()
	config, ok, err := serverConfig(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Skipf("no MySQL server: set %s to run the integration tests (see database/README.md)", DSNVariable)
	}
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	name := prefix + hex.EncodeToString(suffix)
	server := open(t, *config)
	manage := func(verb string) {
		t.Helper()
		if err := checkName(name); err != nil {
			t.Fatal(err)
		}
		if _, err := server.Exec(verb + " DATABASE `" + name + "`"); err != nil {
			t.Fatal(err)
		}
	}
	// Plain CREATE fails if the name is taken, so only a database made here is dropped.
	manage("CREATE")
	t.Cleanup(func() { manage("DROP") })

	config.DBName = name
	created := At(*config, now)
	var mode, zone string
	if err := open(t, created).QueryRow("SELECT @@session.sql_mode, @@session.time_zone").Scan(&mode, &zone); err != nil {
		t.Fatal(err)
	}
	if mode != strictMode {
		t.Fatalf("the server's sql_mode is %q, want MySQL 8.0's default %q", mode, strictMode)
	}
	if zone != "+00:00" {
		t.Fatalf("the session time zone is %q, want UTC", zone)
	}
	return created
}

// Seeded creates a database with the schema and the seed, loaded at LoadTime.
func Seeded(t testing.TB) mysql.Config {
	t.Helper()
	config := Empty(t, LoadTime)
	db := open(t, config)
	MigrateUp(t, db)
	Seed(t, db)
	return config
}

// At returns the same database with the clock stopped at now, or running as usual when
// now is zero. MySQL's CURRENT_TIMESTAMP and UTC_TIMESTAMP() both follow the session's
// timestamp variable.
func At(config mysql.Config, now time.Time) mysql.Config {
	moved := *config.Clone()
	delete(moved.Params, "timestamp")
	if !now.IsZero() {
		moved.Params["timestamp"] = fmt.Sprint(now.Unix())
	}
	return moved
}

func open(t testing.TB, config mysql.Config) *sql.DB {
	t.Helper()
	connector, err := mysql.NewConnector(&config)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(connector)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

// MigrateUp applies every schema file in date order, and MigrateDown undoes them.
func MigrateUp(t testing.TB, db *sql.DB) {
	t.Helper()
	apply(t, db, files(t, "schema/*_up.sql"))
}

func MigrateDown(t testing.TB, db *sql.DB) {
	t.Helper()
	paths := files(t, "schema/*_down.sql")
	slices.Reverse(paths)
	apply(t, db, paths)
}

// Seed loads the development data into a migrated database.
func Seed(t testing.TB, db *sql.DB) {
	t.Helper()
	apply(t, db, files(t, "seed/*.sql"))
}

func files(t testing.TB, pattern string) []string {
	t.Helper()
	paths, err := fs.Glob(migrations.Files, pattern)
	if err != nil || len(paths) == 0 {
		t.Fatalf("no migrations match %s: %v", pattern, err)
	}
	return paths // Glob sorts them, and the names start with the date.
}

// apply splits each file on semicolons, which the files promise a runner can do.
func apply(t testing.TB, db *sql.DB, paths []string) {
	t.Helper()
	for _, path := range paths {
		content, err := migrations.Files.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range strings.Split(string(content), ";") {
			if strings.TrimSpace(statement) == "" {
				continue
			}
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("%s: %v\n%s", path, err, statement)
			}
		}
	}
}
