# Database Standards

Applies to **every database design** in every project built on these baselines: new tables, column
changes, migrations and the Go entities/repositories that map them. Source: `receivable-api/docs/database-standards.md`.
Violations are rejected in code review.

The core idea: **the database is a dumb store.** It keeps rows and their identity. Every rule
(required fields, uniqueness, references, allowed values, derived values, side effects) lives in the
Go service layer, where it is typed and unit-tested.

---

## 1. Naming

### 1.1 Tables are singular

One row = one instance. Plurals belong in the API/UI.

| ✅ Correct          | ❌ Wrong             |
| ------------------- | -------------------- |
| `user`              | `users`              |
| `customer`          | `customers`          |
| `customer_approval` | `customer_approvals` |

Quote names that are SQL keywords: `"user"`.

### 1.2 English only, `snake_case`

Table and column names are English and `snake_case`, even when the UI shows a local-language label.

| ✅ Correct          | ❌ Wrong                                         |
| ------------------- | ------------------------------------------------ |
| `customer`          | `pelanggan` (not English)                        |
| `full_name`         | `nama_lengkap` (not English)                     |
| `birth_date`        | `tanggal_lahir` (not English), `BirthDate` (case) |
| `marital_status`    | `maritalStatus` (camelCase)                      |

The Go struct may use other field names, but then each field needs an explicit column mapping
(e.g. GORM `column:full_name`, or the column list in the SQL query) to the English column.

### 1.3 Common columns

| Column         | Type          | Meaning                                         |
| -------------- | ------------- | ----------------------------------------------- |
| `id`           | `VARCHAR(36)` | primary key, UUID minted by the app (§2)        |
| `<entity>_id`  | `VARCHAR(36)` | reference to another table's `id` (no FK, §3)   |
| `created_at`   | `TIMESTAMPTZ` | set by the app on insert                        |
| `updated_at`   | `TIMESTAMPTZ` | set by the app on every update                  |
| `deleted_at`   | `TIMESTAMPTZ` | soft delete; `NULL` = live row                  |

---

## 2. Primary key: UUID stored as `VARCHAR(36)`

- Every table has `id VARCHAR(36) PRIMARY KEY`. Never `uuid`, `serial`, `bigserial` or `int`.
- `36` is the textual UUID form (`8-4-4-4-12` hex with hyphens).
- **No DB default.** The application sets the ID before insert (e.g. `uuid.NewString()` in the
  repository, or a GORM `BeforeCreate` hook). A missing mint then fails loudly as a NULL PK instead
  of being hidden by a default.
- Columns referencing another table are also `VARCHAR(36)`.
- Composite or natural primary keys are not allowed.

---

## 3. No constraints, indexes or logic in the database

**Forbidden in every migration:**

| ❌ Forbidden                         | Example                                            | Where it lives instead                               |
| ------------------------------------ | -------------------------------------------------- | ---------------------------------------------------- |
| `FOREIGN KEY` / `REFERENCES`         | `customer_id VARCHAR(36) REFERENCES customer (id)` | service checks the referenced row exists             |
| `UNIQUE`                             | `email VARCHAR(255) UNIQUE`                        | service checks inside the write transaction (`SELECT … FOR UPDATE`) |
| `NOT NULL`                           | `name VARCHAR(255) NOT NULL`                       | input validation (`validate:"required"`)             |
| `CHECK`                              | `CHECK (status IN ('active','suspended'))`         | typed Go constants + service validation              |
| `INDEX` / `UNIQUE INDEX` / partial   | `CREATE INDEX idx_customer_status …`               | fix in the app: paginate, denormalise, cache         |
| `TRIGGER`                            | `CREATE TRIGGER trg_… BEFORE INSERT …`             | the use case that performs the write / domain event  |
| Stored `FUNCTION` / `PROCEDURE`      | `CREATE FUNCTION lower_email() …`                  | service code                                         |
| `GENERATED ALWAYS AS …`              | `GENERATED ALWAYS AS (lower(email)) STORED`        | computed in Go before save                           |
| `DEFAULT` (any column)               | `created_at TIMESTAMPTZ DEFAULT now()`             | the app sets the value                               |
| Aggregate / transform `VIEW`         | `CREATE VIEW v_active_customer AS …`               | repository query or API projection                   |
| `ON DELETE` / `ON UPDATE` cascades   | `… ON DELETE CASCADE`                              | the use case that deletes/updates                    |

**Allowed:**

- `PRIMARY KEY` on `id` only — the one thing the DB enforces is row identity.
- `CREATE EXTENSION` for infrastructure (e.g. `pgcrypto`).
- `CREATE TYPE` for bare data types only. Prefer `VARCHAR` + Go constants over enums.
- Bookkeeping columns `created_at`, `updated_at`, `deleted_at`.

### Decision rule

When you reach for a DB-level guarantee, move it to the service instead:

1. Bad data can be inserted? → validate in the write service, not `CHECK`/`NOT NULL`.
2. Two rows can collide? → check uniqueness inside the transaction, not `UNIQUE`.
3. Lookup is slow? → fix it in the application, not `CREATE INDEX`.
4. A write must cascade? → do it in the use case, not `FOREIGN KEY … ON DELETE`.
5. A write must touch another table? → emit a domain event, not a `TRIGGER`.

### Example

```sql
-- ✅ Correct: pure schema
CREATE TABLE IF NOT EXISTS "user" (
    id          VARCHAR(36) PRIMARY KEY,
    name        VARCHAR(255),
    email       VARCHAR(255),
    status      VARCHAR(20),
    created_at  TIMESTAMPTZ,
    updated_at  TIMESTAMPTZ,
    deleted_at  TIMESTAMPTZ
);

-- ❌ Wrong: FK + UNIQUE + NOT NULL + CHECK + DEFAULT + index + trigger
CREATE TABLE "users" (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email       VARCHAR(255) NOT NULL UNIQUE,
    org_id      VARCHAR(36)  NOT NULL REFERENCES organization (id),
    status      VARCHAR(20)  NOT NULL CHECK (status IN ('active', 'suspended')),
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX idx_user_status ON "users" (status);
CREATE TRIGGER trg_user_normalise_email BEFORE INSERT ON "users"
FOR EACH ROW EXECUTE FUNCTION lower_email();
```

---

## 4. Migrations

Tool: [golang-migrate](https://github.com/golang-migrate/migrate), sequenced SQL files in
`db/migrations/postgres/` (embedded via `db/embed.go` so the server can migrate at startup).

### 4.1 Create

Every change is an up/down pair made by the Makefile helper:

```bash
make migrate-create name=add_customer_phone
```

```
db/migrations/postgres/
  000123_add_customer_phone.up.sql
  000123_add_customer_phone.down.sql
```

`name=` rules:

- `snake_case`, starts with a verb: `create_*`, `add_*`, `alter_*`, `rename_*`, `seed_*` / `backfill_*` (approval required), `drop_*` (owner only) — see §4.2.
- At most 40 characters. No timestamp or counter — `migrate` adds the sequence number.
- Never edit a migration that has been merged; add a new one.

### 4.2 DDL only — DML needs approval, destructive SQL is forbidden

Migrations change the **schema**, not the **data**. Every statement falls into one of three levels:

| Level | Statements | Rule |
| ----- | ---------- | ---- |
| ✅ **Allowed** — DDL | `CREATE TABLE`, `ALTER TABLE … ADD COLUMN`, `ALTER TABLE … RENAME …`, `ALTER COLUMN … TYPE`, `CREATE EXTENSION`, `CREATE TYPE` | write freely (still following the dumb-store rules) |
| ⚠️ **Approval required** — DML that adds or changes rows | `INSERT`, `UPDATE`, `INSERT … ON CONFLICT` (seed data, backfills) | not allowed by default. Ask the project owner first, write it only after an explicit yes, and put it in its own `seed_*` / `backfill_*` migration — never mixed with DDL |
| ⛔ **Forbidden** — destructive or row-specific | `DELETE`, `TRUNCATE`, `DROP DATABASE` / `SCHEMA` / `TABLE` / `COLUMN` / `TYPE`, and any DML that targets specific records (hard-coded `id`, email, code, …) | never written by a developer tool or AI assistant. Only **suggest** the statement in chat or in the PR description; the project owner adds it to a migration manually |

- **One exception, for rollback only:** a `down.sql` may `DROP` exactly the objects its own `up.sql`
  created (`DROP TABLE IF EXISTS <new_table>`, `ALTER TABLE … DROP COLUMN IF EXISTS <new_column>`). It
  may never drop anything that existed before the pair.
- The `down.sql` of an approved seed needs a `DELETE`, so it falls under ⛔: suggest it, the owner writes it.
- Migrations that are already merged and contain DML stay as they are (they are history); the rule applies to every new migration.
- `drop_*` migrations are therefore always written by the project owner.

### 4.3 Write

- Start the `up.sql` with a short header comment: what the table/change is for, and what each
  non-obvious column holds.
- Use `IF NOT EXISTS` / `IF EXISTS` so a reverted migration can be re-applied.
- `down.sql` must restore the exact previous schema (`DROP TABLE IF EXISTS …`, `DROP COLUMN IF EXISTS …`).

### 4.4 Apply

The Makefile targets are thin wrappers over the app's own CLI — `go run ./cmd/server db migrate up [step] --schema=<name>`
(Cobra `db migrate up|down|version|force`, [go-fiber-standards §13](go-fiber-standards.md)). It runs the same
embedded files and config as the server's startup auto-migrate, so no external `migrate` binary is needed to apply
(only `make migrate-create` uses it, to write the file pair). `step` and `schema` are optional; empty means "all
pending" / the configured `database.main.schema`.

```bash
make migrate-up                          # all pending
make migrate-up step=1                   # next one only
make migrate-up schema=<name>_test       # another schema (created if missing)
make migrate-down step=1                 # roll back one (default 1; there is no "down all")
make migrate-version                     # current version
make migrate-force version=N             # only to recover from a dirty state
```

Makefile shape (keep this form in every project):

```make
migrate-up: ## Apply pending migrations (step=N for N only, schema=x for another schema)
	@echo "--- running db migration ---"
	@go run ./cmd/$(APP) db migrate up $(step) --schema=$(schema)
```

### 4.5 No deletion — files, storage, databases, scripts, code

Beyond SQL, **no deletion of any kind** is written or run by a developer tool or AI assistant:

| ⛔ Forbidden | Examples |
| ----------- | -------- |
| Deleting files or file systems | `rm`, `rmdir`, `unlink`, `shred`, `truncate`, `find -delete`, `git clean`, `git rm`, `mkfs`, `dd of=` |
| Deleting databases or data stores | `dropdb`, `redis-cli FLUSHALL/DEL`, `mongosh … dropDatabase()`, `prisma migrate reset`, `migrate … drop` |
| Deleting storage or infrastructure | `aws s3 rm/rb`, `aws … delete-*`, `gsutil rm`, `gcloud … delete`, `az … delete`, `mc rm`, `rclone purge`, `docker rm/rmi/volume rm/prune`, `kubectl delete`, `terraform destroy` |
| Scripts that do any of the above | `.sh`, `Makefile`, CI `.yml`, `package.json` scripts |
| Hard-delete application code | Go `os.Remove*`, GORM `Unscoped().Delete`, S3/MinIO `DeleteObject`/`RemoveObject`/`DeleteBucket`, GCS `.Delete()`, Python `os.remove`/`shutil.rmtree`/`Path.unlink`, Node `fs.rm`/`fs.unlink`/`rimraf` |

- **Deletion features in the app are soft deletes only:** set `deleted_at`, never remove the row, file or object.
- **Suggest, don't do:** show the command or code in chat (or the PR description); the project owner runs or adds it manually.
- **Allowed exceptions:** cleaning build output (`bin/`, `tmp/`, `dist/`, `build/`, `coverage.out`), an AI assistant's own scratch directory, and the `down.sql` rollback rule above.
- **Existing code stays:** files that already contain deletions are left as they are; the rule applies to what is newly written.
- Enforced for Claude Code by the user-level hook `~/.claude/hooks/block-destructive.py`.

---

## 5. Go side (what replaces the constraints)

Because the DB enforces nothing, the code must:

- **Mint IDs** in the repository/model before insert; set `created_at`/`updated_at` from the app clock.
- **Validate required fields and formats** on the input DTO (`validate` tags) — see each baseline's STANDARDS.md.
- **Check uniqueness and references** in the service, inside the same transaction as the write, and return
  `apperror.Conflict` / `apperror.NotFound` / `apperror.Validation`.
- **Filter soft-deleted rows** (`deleted_at IS NULL`) in every read; delete = set `deleted_at`.
- **Unit-test** each of these rules in `service_test.go`.

### 5.1 Data access: GORM for CRUD, raw SQL only for complex `SELECT`

- **Standard CRUD goes through GORM** — `Create`, `First`, `Find`, `Where`, `Updates`, `Save`, `Delete`
  (soft, via a `gorm.DeletedAt` field). Never hand-write `INSERT`/`UPDATE`/`DELETE` with `tx.Exec(...)` or `db.Raw(...)`.

  ```go
  // ✗ not allowed
  tx.Exec(`INSERT INTO "user" (id, organization_id, full_name, ...) VALUES (?, ?, ?, ...)`, ...)

  // ✓
  tx.Create(&u)
  ```

- **Raw SQL is allowed only for read-only `SELECT` on complex queries** (multi-table joins, aggregates, reports,
  BFF views — see below): `db.Raw(query, args...).Scan(&rows)`, always with `?` placeholders, never string concatenation.
  Keep the query in the repository, scan into a view struct, and still apply `deleted_at IS NULL` for every table.
- **No `AutoMigrate`.** Schema changes are golang-migrate files only (§4); GORM tags map columns, they don't define constraints.

### 5.2 BFF views on the same REST resource

Screens that need a joined/aggregated shape get a **view of the same resource**, not a new endpoint:

- `GET /api/v1/invoices?view=summary`, `GET /api/v1/invoices/:id?view=detail` — no `/bff/...`, no `/invoice-summaries`.
- No `view` = the plain entity (GORM CRUD). Each view has its own `…<View>Output` DTO and repository method
  (e.g. `ListSummary`), and may use a raw `SELECT` (§5.1).
- Views are read-only (`GET` only); pagination/search params work the same. An unknown `view` → `400` validation error.

---

## 6. Review checklist

- [ ] Table name is singular.
- [ ] Table and column names are English, `snake_case`.
- [ ] Primary key is `id VARCHAR(36) PRIMARY KEY`, no default; references are `VARCHAR(36)`.
- [ ] No `FOREIGN KEY` / `REFERENCES` / cascades.
- [ ] No `UNIQUE`, `NOT NULL`, `CHECK` or `DEFAULT`.
- [ ] No `INDEX` of any kind.
- [ ] No `TRIGGER`, stored `FUNCTION`/`PROCEDURE`, `GENERATED` column or transform `VIEW`.
- [ ] Timestamps are `TIMESTAMPTZ`; soft delete via `deleted_at`.
- [ ] Migration is DDL only. Any `INSERT`/`UPDATE` was explicitly approved and sits in its own `seed_*`/`backfill_*` migration.
- [ ] No `DELETE`, `TRUNCATE`, `DROP` or row-specific DML written by a tool/AI; `down.sql` drops only what its own `up.sql` created.
- [ ] No new deletion anywhere (§4.5): no deletion commands or scripts, no hard-delete code; deletes are soft (`deleted_at`).
- [ ] `up.sql` and `down.sql` both exist, made with `make migrate-create name=<verb>_<scope>`, header comment present.
- [ ] `make migrate-up` works on a fresh database, and `migrate-down` then `migrate-up` again works.
- [ ] Service enforces the moved rules (IDs, required, unique, references, soft delete) with tests.
- [ ] CRUD uses GORM; no `Exec`/`Raw` `INSERT`/`UPDATE`/`DELETE`. Raw SQL only for complex read-only `SELECT` (§5.1).
- [ ] Complex read shapes are `?view=` on the existing resource, not new endpoints (§5.2).
