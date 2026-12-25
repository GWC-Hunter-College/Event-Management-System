package dbtest

import "testing"

func TestDatabaseNames(t *testing.T) {
	for name, ok := range map[string]bool{
		"ems_test_1f":         true,
		"ems_test_":           false,
		"ems":                 false,
		"STAGING":             false,
		"production_ems_test": false,
		"ems_test_a`; DROP":   false,
		"":                    false,
	} {
		if err := checkName(name); (err == nil) != ok {
			t.Errorf("checkName(%q) = %v", name, err)
		}
	}
}

func TestServerConfig(t *testing.T) {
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
			_, ok, err := serverConfig(func(key string) string {
				return map[string]string{DSNVariable: test.dsn, "CI": test.ci}[key]
			})
			if ok != test.ok || (err != nil) != test.err {
				t.Errorf("ok = %v, err = %v", ok, err)
			}
		})
	}
}
