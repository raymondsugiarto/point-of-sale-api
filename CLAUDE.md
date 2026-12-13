# point-of-sale-api

Go API of BrewFlow. Product: `../docs/PRD.md`. Brand: `../coffee-web/.brand/brand-guideline.md` (also `../AGENTS.md`).

Before writing or changing code in any language, read the matching standard in
`/Users/raymondsugiarto/Workspace/knowledge/` (start with its `README.md`) and follow it. They override
habits and other projects' conventions (including `receivable-*`):

| Language / area | Read first |
| --- | --- |
| Go (Fiber API) | `go-fiber-baseline/STANDARDS.md` |
| React / Next.js | `react-nextjs-baseline/STANDARDS.md` |
| Vue / Quasar | `vue-quasar-baseline/STANDARDS.md` |
| Any database, table, migration, query | `database-standards.md` |

If the standard and a request conflict, say so and ask; do not silently deviate. Brand rules still come from
`coffee-web/.brand/brand-guideline.md`.

## Project rules

- Layout, layers, envelope, errors, validation, CLI: `docs/go-fiber-standards.md` (copy of the knowledge baseline). One package
  per module under `internal/module/<module>`; shared packages directly under `internal/`.
- Database: `docs/database-standards.md`. GORM for all CRUD (never `Exec`/`Raw` for INSERT/UPDATE/DELETE); raw SQL only for
  read-only SELECT; soft delete via `deleted_at`; app mints ids and sets timestamps; no AutoMigrate. Down migrations are written by the owner.
- Console routes: `access.Guard` (`Platform(...)` / `Organization(...)`) = signed-in staff token + permission. A customer token
  (`act = CUSTOMER`) must never open a console route (tested in `internal/authn`).
- Before reporting done: `go build ./... && go vet ./... && go test -race ./...`.
