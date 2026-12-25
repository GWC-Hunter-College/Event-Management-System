package config

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func complete() map[string]string {
	return map[string]string{
		"EMS_MYSQL_DSN":            "ems:secret@tcp(db.example.org:3306)/ems?tls=true",
		"EMS_COGNITO_USER_POOL_ID": "us-east-1_abc123",
		"EMS_COGNITO_CLIENT_ID":    "client",
		"EMS_IMAGE_BUCKET":         "images",
	}
}

func TestLoad(t *testing.T) {
	config, err := Load(env(complete()))
	if err != nil {
		t.Fatal(err)
	}
	for what, pair := range map[string][2]any{
		"address":   {config.Addr, ":8080"},
		"origins":   {config.AllowedOrigins, []string{"*"}},
		"issuer":    {config.CognitoIssuer, "https://cognito-idp.us-east-1.amazonaws.com/us-east-1_abc123"},
		"client":    {config.CognitoClientID, "client"},
		"bucket":    {config.ImageBucket, "images"},
		"password":  {config.MySQL.Passwd, "secret"},
		"database":  {config.MySQL.DBName, "ems"},
		"TLS":       {config.MySQL.TLSConfig, "true"},
		"time type": {config.MySQL.ParseTime, true},
		"time zone": {config.MySQL.Loc, time.UTC},
		"session":   {config.MySQL.Params["time_zone"], "'+00:00'"},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s = %v, want %v", what, pair[0], pair[1])
		}
	}

	values := complete()
	values["EMS_ADDR"] = "127.0.0.1:9000"
	values["EMS_ALLOWED_ORIGINS"] = "https://a.example.org, http://localhost:5173"
	// Settings the queries can't work with are overruled.
	values["EMS_MYSQL_DSN"] = "ems@tcp(db)/ems?loc=Local&parseTime=false&clientFoundRows=true&time_zone=%27-05:00%27"
	if config, err = Load(env(values)); err != nil {
		t.Fatal(err)
	}
	if config.Addr != "127.0.0.1:9000" || !reflect.DeepEqual(config.AllowedOrigins, []string{"https://a.example.org", "http://localhost:5173"}) {
		t.Errorf("got %q %q", config.Addr, config.AllowedOrigins)
	}
	if db := config.MySQL; !db.ParseTime || db.Loc != time.UTC || db.ClientFoundRows || db.Params["time_zone"] != "'+00:00'" {
		t.Errorf("database settings = %+v", db)
	}
}

func TestLoadReportsEveryProblemWithoutThePassword(t *testing.T) {
	_, err := Load(env(nil))
	for _, name := range []string{"EMS_MYSQL_DSN", "EMS_COGNITO_USER_POOL_ID", "EMS_COGNITO_CLIENT_ID"} {
		if err == nil || !strings.Contains(err.Error(), name+" isn't set") {
			t.Errorf("error = %v, want it to name %s", err, name)
		}
	}
	for name, change := range map[string][2]string{
		"no database":           {"EMS_MYSQL_DSN", "ems:hunter2@tcp(db:3306)/"},
		"not a DSN":             {"EMS_MYSQL_DSN", "ems:hunter2@db:3306"},
		"a password with a /":   {"EMS_MYSQL_DSN", "ems:hunter2/@what(db)/ems?tls=nonsense"},
		"not a pool":            {"EMS_COGNITO_USER_POOL_ID", "abc"},
		"an origin with a path": {"EMS_ALLOWED_ORIGINS", "https://example.org/"},
		"a bare host":           {"EMS_ALLOWED_ORIGINS", "https://a.example.org,example.org"},
	} {
		values := complete()
		values[change[0]] = change[1]
		_, err := Load(env(values))
		if err == nil || !strings.Contains(err.Error(), change[0]) {
			t.Errorf("%s: error = %v, want it to name %s", name, err, change[0])
		} else if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: the error shows the password: %v", name, err)
		}
	}
}
