package db

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// forbiddenDDL are the constructs docs/database-standards.md §1.3, §1.4 and
// §2.3 keep out of every migration. A migration is a dumb store: constraints,
// defaults, indexes, triggers and functions live in the Go service layer.
var forbiddenDDL = []struct {
	name string
	re   *regexp.Regexp
}{
	{"FOREIGN KEY / REFERENCES (§1.3)", regexp.MustCompile(`(?i)\b(FOREIGN\s+KEY|REFERENCES)\b`)},
	{"UNIQUE (§1.4)", regexp.MustCompile(`(?i)\bUNIQUE\b`)},
	{"CHECK (§1.4)", regexp.MustCompile(`(?i)\bCHECK\b`)},
	{"NOT NULL (§1.4)", regexp.MustCompile(`(?i)\bNOT\s+NULL\b`)},
	{"DEFAULT (§1.4)", regexp.MustCompile(`(?i)\bDEFAULT\b`)},
	{"INDEX (§1.4)", regexp.MustCompile(`(?i)\bINDEX\b`)},
	{"TRIGGER (§1.4)", regexp.MustCompile(`(?i)\bTRIGGER\b`)},
	{"FUNCTION / PROCEDURE / VIEW (§1.4)", regexp.MustCompile(`(?i)\b(FUNCTION|PROCEDURE|VIEW)\b`)},
	{"GENERATED column (§1.4)", regexp.MustCompile(`(?i)\bGENERATED\b`)},
	{"timestamp without time zone (use TIMESTAMPTZ)", regexp.MustCompile(`(?i)\bTIMESTAMP\b(\s+WITHOUT)?`)},
	{"destructive SQL (§2.3)", regexp.MustCompile(`(?i)\b(DELETE|TRUNCATE|DROP)\b`)},
}

// dml needs the owner's approval and its own seed_ / backfill_ migration.
var dml = regexp.MustCompile(`(?i)\b(INSERT|UPDATE)\b`)

var (
	lineComment = regexp.MustCompile(`--[^\n]*`)
	createTable = regexp.MustCompile(`(?is)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?"?([a-z_]+)"?\s*\((.*?)\n\);`)
)

func upMigrations(t *testing.T) map[string]string {
	t.Helper()
	files, err := fs.Glob(Postgres, PostgresDir+"/*.up.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no up migrations found: %v", err)
	}
	out := make(map[string]string, len(files))
	for _, f := range files {
		b, err := fs.ReadFile(Postgres, f)
		if err != nil {
			t.Fatal(err)
		}
		out[f] = lineComment.ReplaceAllString(string(b), "")
	}
	return out
}

func TestMigrationsAreDumbStoreDDL(t *testing.T) {
	for file, sql := range upMigrations(t) {
		for _, rule := range forbiddenDDL {
			if rule.re.MatchString(sql) {
				t.Errorf("%s: %s", file, rule.name)
			}
		}
		base := file[strings.LastIndex(file, "/")+1:]
		approved := strings.Contains(base, "_seed_") || strings.Contains(base, "_backfill_")
		if !approved && dml.MatchString(sql) {
			t.Errorf("%s: INSERT/UPDATE needs an approved seed_/backfill_ migration (§2.3)", file)
		}
	}
}

// Every table has the synthetic id and the three bookkeeping columns, typed
// as the standards say (§1.2, §1.5).
func TestEveryTableHasIDAndBookkeeping(t *testing.T) {
	for file, sql := range upMigrations(t) {
		for _, m := range createTable.FindAllStringSubmatch(sql, -1) {
			table, body := m[1], strings.ToLower(m[2])
			if !regexp.MustCompile(`\bid\s+varchar\(36\)\s+primary\s+key\b`).MatchString(body) {
				t.Errorf("%s: table %s: id must be `id VARCHAR(36) PRIMARY KEY`", file, table)
			}
			if strings.Count(body, "primary key") != 1 {
				t.Errorf("%s: table %s: only the id may be a primary key", file, table)
			}
			for _, col := range []string{"created_at", "updated_at", "deleted_at"} {
				if !regexp.MustCompile(`\b` + col + `\s+timestamptz\b`).MatchString(body) {
					t.Errorf("%s: table %s: %s must be TIMESTAMPTZ", file, table, col)
				}
			}
		}
	}
}
