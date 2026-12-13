package database

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"

	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver

	"github.com/raymondsugiarto/point-of-sale-api/config"
	"github.com/raymondsugiarto/point-of-sale-api/db"
)

var schemaName = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// Migrator runs the embedded golang-migrate files (db/migrations/postgres) against one schema.
// It is the single migration path: `server db migrate …` (make migrate-*) and the server's
// startup auto-migrate both use it, so they share the schema_migrations table and the Postgres
// advisory lock (two containers starting together migrate once).
type Migrator struct {
	m   *migrate.Migrate
	log *slog.Logger
}

// NewMigrator opens the migration source and the target schema, creating the schema when it is
// missing. Close it when done.
func NewMigrator(cfg config.Database, log *slog.Logger) (*Migrator, error) {
	conn, err := sql.Open("pgx", dsn(cfg))
	if err != nil {
		return nil, fmt.Errorf("migrate: open: %w", err)
	}
	if err := ensureSchema(conn, cfg.Schema); err != nil {
		_ = conn.Close()
		return nil, err
	}
	driver, err := migratepgx.WithInstance(conn, &migratepgx.Config{SchemaName: cfg.Schema})
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("migrate: driver: %w", err)
	}
	src, err := iofs.New(db.Postgres, db.PostgresDir)
	if err != nil {
		_ = driver.Close()
		return nil, fmt.Errorf("migrate: source: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", src, cfg.Dbname, driver)
	if err != nil {
		_ = driver.Close()
		return nil, fmt.Errorf("migrate: init: %w", err)
	}
	return &Migrator{m: m, log: log}, nil
}

// Close releases the source and the connection.
func (mg *Migrator) Close() { _, _ = mg.m.Close() }

// Version returns the current version (0 on a fresh database) and whether it is dirty.
func (mg *Migrator) Version() (uint, bool, error) {
	v, dirty, err := mg.m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("migrate: read version: %w", err)
	}
	return v, dirty, nil
}

// Up applies pending migrations: steps <= 0 applies all, steps > 0 applies at most that many.
// It is a no-op when the schema is current and refuses to run on a dirty version.
func (mg *Migrator) Up(steps int) error {
	before, err := mg.cleanVersion()
	if err != nil {
		return err
	}
	if steps > 0 {
		err = mg.m.Steps(steps)
	} else {
		err = mg.m.Up()
	}
	return mg.report("up", before, err)
}

// Down rolls back steps migrations (at least one; there is no "down all").
func (mg *Migrator) Down(steps int) error {
	if steps < 1 {
		steps = 1
	}
	before, err := mg.cleanVersion()
	if err != nil {
		return err
	}
	return mg.report("down", before, mg.m.Steps(-steps))
}

// Force marks the database as version v without running anything; use it only to leave a dirty state.
func (mg *Migrator) Force(v int) error {
	if err := mg.m.Force(v); err != nil {
		return fmt.Errorf("migrate: force %d: %w", v, err)
	}
	mg.log.Info("database migration version forced", "version", v)
	return nil
}

func (mg *Migrator) cleanVersion() (uint, error) {
	v, dirty, err := mg.Version()
	if err != nil {
		return 0, err
	}
	if dirty {
		return 0, fmt.Errorf("migrate: database is dirty at version %d; fix it, then run `make migrate-force version=N`", v)
	}
	return v, nil
}

func (mg *Migrator) report(dir string, before uint, err error) error {
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate: %s from version %d: %w", dir, before, err)
	}
	after, _, _ := mg.Version()
	if errors.Is(err, migrate.ErrNoChange) || after == before {
		mg.log.Info("database migrations up to date", "version", after)
	} else {
		mg.log.Info("database migrated", "direction", dir, "from", before, "to", after)
	}
	return nil
}

// Migrate applies every pending up migration. The server calls it at startup when
// database.main.autoMigrate is true.
func Migrate(cfg config.Database, log *slog.Logger) error {
	mg, err := NewMigrator(cfg, log)
	if err != nil {
		return err
	}
	defer mg.Close()
	return mg.Up(0)
}

// ensureSchema creates schema when it is missing (a fresh database). Existence is checked first
// so a database user without CREATE rights still starts when the schema is already there.
func ensureSchema(conn *sql.DB, schema string) error {
	if schema == "" || schema == "public" {
		return nil
	}
	var exists bool
	const probe = `SELECT EXISTS (SELECT 1 FROM information_schema.schemata WHERE schema_name = $1)`
	if err := conn.QueryRow(probe, schema).Scan(&exists); err != nil {
		return fmt.Errorf("migrate: check schema %q: %w", schema, err)
	}
	if exists {
		return nil
	}
	if !schemaName.MatchString(schema) {
		return fmt.Errorf("migrate: schema %q does not exist and is not a plain identifier; create it by hand", schema)
	}
	if _, err := conn.Exec(`CREATE SCHEMA IF NOT EXISTS "` + schema + `"`); err != nil {
		// Two servers starting together can both see the schema missing; fine if it exists now.
		if again := conn.QueryRow(probe, schema).Scan(&exists); again == nil && exists {
			return nil
		}
		return fmt.Errorf("migrate: create schema %q: %w", schema, err)
	}
	return nil
}
