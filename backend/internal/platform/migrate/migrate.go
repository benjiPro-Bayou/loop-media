// Package migrate applies each module's goose migrations into its own
// schema, with a version table per schema.
package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver for goose
	"github.com/pressly/goose/v3"

	dbfs "github.com/benjipro-bayou/loop-media/backend/db"
)

// Up creates the module schemas and applies all pending migrations.
func Up(ctx context.Context, dsn string) error {
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	for _, schema := range dbfs.Schemas {
		if _, err := sqlDB.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return fmt.Errorf("create schema %s: %w", schema, err)
		}
		sub, err := fs.Sub(dbfs.Migrations, "migrations/"+schema)
		if err != nil {
			return err
		}
		p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, sub,
			goose.WithTableName(schema+".goose_db_version"))
		if err != nil {
			return fmt.Errorf("goose provider %s: %w", schema, err)
		}
		if _, err := p.Up(ctx); err != nil {
			return fmt.Errorf("migrate %s: %w", schema, err)
		}
	}
	return nil
}
