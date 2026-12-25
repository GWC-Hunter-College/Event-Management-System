// Command server runs the API. Its settings are environment variables: see "Running the
// server" in api/README.md.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/auth"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/config"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/server"
	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/storage"
	"github.com/GWC-Hunter-College/Event-Management-System/database/client"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	// Hosts send SIGTERM to stop a server, and Ctrl-C sends an interrupt.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv, log); err != nil {
		log.Error("the server stopped", "error", err)
		os.Exit(1)
	}
}

// run starts the server, and returns once ctx is done and the last request has finished.
func run(ctx context.Context, getenv func(string) string, log *slog.Logger) error {
	settings, err := config.Load(getenv)
	if err != nil {
		return err
	}
	db, err := client.Open(settings.MySQL)
	if err != nil {
		return err
	}
	defer db.Close()
	// Small MySQL servers allow few connections, and other programs need some too.
	db.LimitPool(10, 3*time.Minute)
	if err := reach(ctx, db); err != nil {
		return err
	}
	images, err := storage.OpenS3(ctx, settings.ImageBucket)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", settings.Addr)
	if err != nil {
		return err
	}
	return server.Serve(ctx, listener, server.New(server.Deps{
		DB:             db,
		Tokens:         auth.NewCognito(settings.CognitoIssuer, settings.CognitoClientID),
		Files:          images,
		AllowedOrigins: settings.AllowedOrigins,
		Log:            log,
	}), log)
}

// reach checks the database at once, so a wrong setting shows up when the server is
// deployed and not with the first request.
func reach(ctx context.Context, db *client.Client) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.Ping(ctx); err != nil {
		return fmt.Errorf("can't reach the database: %w", err)
	}
	return nil
}
