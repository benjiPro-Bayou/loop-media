// Command migrate applies database migrations for every module schema.
// The DSN is read from the file named by LOOP_DB_DSN_FILE (rendered by the
// Vault agent), never from an environment variable.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/migrate"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/secrets"
)

func main() {
	dsn, err := secrets.ReadFile(os.Getenv("LOOP_DB_DSN_FILE"))
	if err == nil {
		err = migrate.Up(context.Background(), dsn)
	}
	if err != nil {
		slog.Error("migrate failed", "err", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")
}
