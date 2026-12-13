// Package db embeds the SQL migrations so the server binary can apply
// them at startup (internal/database.Migrate) without the migrate CLI or
// the files on disk. The Makefile's migrate-* targets keep using the same
// files from db/migrations/postgres.
package db

import "embed"

// Postgres holds db/migrations/postgres/*.sql (golang-migrate naming:
// NNNNNN_name.up.sql / .down.sql).
//
//go:embed migrations/postgres/*.sql
var Postgres embed.FS

// PostgresDir is the directory inside Postgres that holds the files.
const PostgresDir = "migrations/postgres"
