// Package architecture enforces the module rule: a domain module exposes
// only its service interface, and never reads another module's tables.
package architecture

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const modPath = "github.com/benjipro-bayou/loop-media/backend/internal/"

var schemas = []string{"platform", "audit", "users", "content", "social", "payments", "integrations", "moderation", "notifications", "messages", "helpdesk", "ads", "live", "analytics", "coins", "shop"}

// No module imports another module's store (its generated table access).
func TestModulesDoNotImportOtherModulesStores(t *testing.T) {
	root := "../../internal"
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		owner := strings.Split(rel, string(filepath.Separator))[0]
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			rest, ok := strings.CutPrefix(p, modPath)
			if !ok {
				continue
			}
			parts := strings.Split(rest, "/")
			if parts[0] != owner && len(parts) > 1 && parts[1] == "store" {
				t.Errorf("%s imports %s: use that module's Service instead", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Each module's queries and migrations touch only its own schema (the
// platform outbox and idempotency tables are written through package
// events and httpx, not from module queries).
func TestQueriesAndMigrationsStayInOwnSchema(t *testing.T) {
	ref := regexp.MustCompile(`\b(` + strings.Join(schemas, "|") + `)\.[a-z_]+`)
	for _, dir := range []string{"../../db/queries", "../../db/migrations"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			owner := e.Name()
			files, _ := filepath.Glob(filepath.Join(dir, owner, "*.sql"))
			for _, f := range files {
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				for _, line := range strings.Split(string(b), "\n") {
					line, _, _ = strings.Cut(line, "--") // ignore SQL comments
					for _, m := range ref.FindAllStringSubmatch(line, -1) {
						if m[1] != owner {
							t.Errorf("%s references %s (owned by %s)", f, m[0], m[1])
						}
					}
				}
			}
		}
	}
}
