// Package standards holds no code: it carries the test that keeps the Go source in line with the
// data-access rules of database-standards.md (§4.5 no deletion, §5 the Go side).
package standards

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// forbiddenGo are the patterns database-standards.md rules out of application code:
//   - the application sets every value, timestamps included: no database clock (now(), CURRENT_TIMESTAMP);
//   - CRUD goes through GORM: no hand-written INSERT / UPDATE / DELETE in Exec or Raw (§5.1);
//   - deleting is soft (set deleted_at): no hard delete, no file removal (§4.5).
var forbiddenGo = []struct {
	name string
	re   *regexp.Regexp
}{
	{"database clock (pass a time from the service, §3)", regexp.MustCompile(`(?i)\b(now\(\)|current_timestamp|current_date)\b`)},
	{"hand-written INSERT/UPDATE/DELETE (use GORM, §5.1)", regexp.MustCompile(`(?is)\.(Exec|Raw)\(\s*[` + "`" + `"]\s*(INSERT|UPDATE|DELETE)\b`)},
	{"GORM Unscoped (§4.5)", regexp.MustCompile(`\.Unscoped\(`)},
	{"GORM hard delete tx.Delete(…) (§4.5: soft delete = set deleted_at)", regexp.MustCompile(`\b(tx|db|r\.db)(\.[A-Za-z]+\([^)]*\))*\.Delete\(`)},
	{"hard-delete SQL (§4.2/§4.5)", regexp.MustCompile(`(?i)\b(DELETE\s+FROM|TRUNCATE\s+TABLE|DROP\s+(TABLE|COLUMN|SCHEMA|DATABASE|TYPE))\b`)},
	{"file removal (§4.5)", regexp.MustCompile(`\bos\.Remove(All)?\(`)},
	{"AutoMigrate (§5.1)", regexp.MustCompile(`\.AutoMigrate\(`)},
	{"os.Getenv outside config (Go standard §6)", regexp.MustCompile(`\bos\.Getenv\(`)},
}

var lineComment = regexp.MustCompile(`(?m)(^|\s)//[^\n]*`)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the source tree")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func TestGoSourceFollowsDataAccessStandards(t *testing.T) {
	root := repoRoot(t)
	for _, dir := range []string{"internal", "cmd", "config"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			b, err := os.ReadFile(path) //nolint:gosec // walks the repo's own source tree
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			src := lineComment.ReplaceAllString(string(b), "$1")
			for _, rule := range forbiddenGo {
				// config/ is the one package allowed to read the environment (.env loading).
				if strings.HasPrefix(rel, "config") && strings.Contains(rule.name, "os.Getenv") {
					continue
				}
				if rule.re.MatchString(src) {
					t.Errorf("%s: %s", rel, rule.name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
