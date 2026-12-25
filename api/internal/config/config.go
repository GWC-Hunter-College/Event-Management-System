// Package config reads the server's settings from environment variables. The full list is
// in api/README.md, under "Running the server".
package config

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
)

type Config struct {
	Addr            string       // where to listen
	MySQL           mysql.Config // the database
	CognitoIssuer   string       // the user pool that signs the tokens
	CognitoClientID string       // the app client the tokens must be for
	ImageBucket     string       // the S3 bucket with the logos, flyers and photos
	AllowedOrigins  []string     // the sites whose pages may call the API, or "*"
}

// Load reads every setting, and reports everything that's wrong at once. No error quotes
// the DSN, because it holds a password.
func Load(getenv func(string) string) (Config, error) {
	var problems []error
	required := func(name string) string {
		value := getenv(name)
		if value == "" {
			problems = append(problems, fmt.Errorf("%s isn't set", name))
		}
		return value
	}
	optional := func(name, otherwise string) string {
		if value := getenv(name); value != "" {
			return value
		}
		return otherwise
	}

	config := Config{
		Addr:            optional("EMS_ADDR", ":8080"),
		CognitoClientID: required("EMS_COGNITO_CLIENT_ID"),
		ImageBucket:     required("EMS_IMAGE_BUCKET"),
	}
	if dsn := required("EMS_MYSQL_DSN"); dsn != "" {
		parsed, err := databaseConfig(dsn)
		if err != nil {
			problems = append(problems, fmt.Errorf("EMS_MYSQL_DSN %w", err))
		}
		config.MySQL = parsed
	}
	if pool := required("EMS_COGNITO_USER_POOL_ID"); pool != "" {
		issuer, err := auth.IssuerURL(pool)
		if err != nil {
			problems = append(problems, fmt.Errorf("EMS_COGNITO_USER_POOL_ID: %w", err))
		}
		config.CognitoIssuer = issuer
	}
	for _, origin := range strings.Split(optional("EMS_ALLOWED_ORIGINS", "*"), ",") {
		origin = strings.TrimSpace(origin)
		if origin != "*" && (!strings.Contains(origin, "://") || strings.HasSuffix(origin, "/")) {
			problems = append(problems, fmt.Errorf("EMS_ALLOWED_ORIGINS: %q isn't an origin, such as https://example.org", origin))
		}
		config.AllowedOrigins = append(config.AllowedOrigins, origin)
	}
	return config, errors.Join(problems...)
}

// databaseConfig applies the settings that database/README.md says the queries need. They
// aren't the operator's choice: with others, times would shift and row counts would lie.
func databaseConfig(dsn string) (mysql.Config, error) {
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		return mysql.Config{}, errors.New("must look like user:password@tcp(host:3306)/database")
	}
	if config.DBName == "" {
		return mysql.Config{}, errors.New("names no database")
	}
	config.ParseTime = true
	config.Loc = time.UTC
	config.ClientFoundRows = false
	if config.Params == nil {
		config.Params = map[string]string{}
	}
	config.Params["time_zone"] = "'+00:00'"
	return *config, nil
}
