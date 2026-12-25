package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/GWC-Hunter-College/Event-Management-System/database/dbtest"
)

func env(dsn string) func(string) string {
	return func(name string) string {
		return map[string]string{
			"EMS_ADDR":                 "127.0.0.1:0", // any free port
			"EMS_MYSQL_DSN":            dsn,
			"EMS_COGNITO_USER_POOL_ID": "us-east-1_test",
			"EMS_COGNITO_CLIENT_ID":    "test-client",
			"EMS_IMAGE_BUCKET":         "test-images",
		}[name]
	}
}

// setAWS gives the AWS SDK made-up settings, and nowhere else to find any.
func setAWS(t *testing.T, accessKey string) {
	for name, value := range map[string]string{
		"AWS_REGION": "us-east-1", "AWS_ACCESS_KEY_ID": accessKey, "AWS_SECRET_ACCESS_KEY": accessKey,
		"AWS_CONFIG_FILE": "/dev/null", "AWS_SHARED_CREDENTIALS_FILE": "/dev/null", "AWS_EC2_METADATA_DISABLED": "true",
	} {
		t.Setenv(name, value)
	}
}

// TestRun starts the real server on a real database, calls it, and stops it.
func TestRun(t *testing.T) {
	setAWS(t, "made-up")
	config := dbtest.Seeded(t)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	lines, out := io.Pipe()
	stopped := make(chan error, 1)
	go func() {
		err := run(ctx, env(config.FormatDSN()), slog.New(slog.NewJSONHandler(out, nil)))
		out.Close()
		stopped <- err
	}()

	log := json.NewDecoder(lines)
	var line struct{ Msg, Address string }
	for line.Msg != "listening" {
		if err := log.Decode(&line); err != nil {
			t.Fatalf("the server never listened: %v, %v", err, <-stopped)
		}
	}
	go func() { _, _ = io.Copy(io.Discard, lines) }()

	response, err := http.Get("http://" + line.Address + "/health")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Errorf("GET /health = %d", response.StatusCode)
	}
	stop()
	select {
	case err := <-stopped:
		if err != nil {
			t.Errorf("run = %v, want nil after a clean stop", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("the server didn't stop")
	}
}

func TestRunFailsAtOnce(t *testing.T) {
	setAWS(t, "")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	config := dbtest.Empty(t, time.Time{})
	for name, test := range map[string]struct {
		getenv func(string) string
		want   string
	}{
		"without settings":         {func(string) string { return "" }, "EMS_MYSQL_DSN isn't set"},
		"with no database to call": {env("ems:hunter2@tcp(127.0.0.1:1)/ems"), "can't reach the database"},
		"without AWS credentials":  {env(config.FormatDSN()), "no AWS credentials"},
	} {
		err := run(context.Background(), test.getenv, log)
		if err == nil || !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: run = %v, want %q", name, err, test.want)
		}
	}
}
