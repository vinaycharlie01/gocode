// Package archtest enforces the dependency rules of ARCHITECTURE.md: the
// hexagon's dependencies point inward, the GUI toolkit stays in its adapter,
// and project automation is Go only.
package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/vinaycharlie01/gocode/"

// root is the repository root, two levels above this package.
const root = "../.."

// allowed lists, per package prefix, the module packages it may import.
// Standard library imports are always allowed; any other third-party import
// must be listed in thirdParty.
var allowed = map[string][]string{
	"internal/base/":        {"internal/base/"},
	"internal/domain/":      {"internal/base/", "internal/domain/"},
	"internal/ports/":       {"internal/base/", "internal/domain/", "internal/ports/"},
	"internal/application/": {"internal/base/", "internal/domain/", "internal/ports/", "internal/application/", "internal/upstream"},
	"internal/adapters/":    {"internal/base/", "internal/domain/", "internal/ports/", "internal/application/", "internal/adapters/", "internal/upstream"},
	"internal/upstream":     {},
	"internal/bootstrap":    {"internal/"},
	"internal/archtest":     {},
	"cmd/":                  {"internal/bootstrap", "internal/adapters/inbound/", "internal/application/", "internal/domain/"},
	"port/tools/":           {"internal/upstream", "internal/base/", "port/tools/"},
}

// thirdParty lists, per import prefix, the package prefixes that may use it.
var thirdParty = map[string][]string{
	"gioui.org": {"internal/adapters/inbound/gui", "cmd/gocode"},
}

func rulesFor(pkg string) ([]string, bool) {
	best := ""
	for prefix := range allowed {
		if strings.HasPrefix(pkg+"/", prefix) || pkg == strings.TrimSuffix(prefix, "/") {
			if len(prefix) > len(best) {
				best = prefix
			}
		}
	}
	rules, ok := allowed[best]
	return rules, ok && best != ""
}

func isStdlib(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

func TestImports(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "upstream" || strings.HasPrefix(d.Name(), ".") && rel != "." {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		pkg := filepath.ToSlash(filepath.Dir(rel))
		rules, ok := rulesFor(pkg)
		if !ok {
			t.Errorf("%s: package %s has no import rule in archtest", rel, pkg)
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range f.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			if isStdlib(imp) {
				continue
			}
			if inner, ok := strings.CutPrefix(imp, module); ok {
				if inner == pkg || strings.HasPrefix(inner, pkg+"/") && strings.HasSuffix(rel, "_test.go") {
					continue
				}
				permitted := false
				for _, r := range rules {
					if strings.HasPrefix(inner+"/", r) || inner == strings.TrimSuffix(r, "/") {
						permitted = true
					}
				}
				// Tests may read the upstream checkout.
				if inner == "internal/upstream" && strings.HasSuffix(rel, "_test.go") {
					permitted = true
				}
				if !permitted {
					t.Errorf("%s imports %s: %s may only import %v", rel, inner, pkg, rules)
				}
				continue
			}
			users, listed := []string(nil), false
			for prefix, u := range thirdParty {
				if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
					users, listed = u, true
				}
			}
			if !listed {
				continue // transitive helpers are vetted in port/dependencies.md
			}
			permitted := false
			for _, u := range users {
				if pkg == u || strings.HasPrefix(pkg, u+"/") {
					permitted = true
				}
			}
			if !permitted {
				t.Errorf("%s imports %s, which only %v may import", rel, imp, users)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Project automation is Go (port/notes.md "Go-only automation"): no shell,
// Python or JavaScript files in the repository. Upstream patches are diffs,
// not scripts.
func TestGoOnlyAutomation(t *testing.T) {
	t.Parallel()
	banned := map[string]bool{".sh": true, ".bash": true, ".zsh": true, ".py": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".ps1": true, ".bat": true, ".cmd": true}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if rel == "upstream" || rel == "out" || rel == "out-exthost" || rel == "out-extensions" || strings.HasPrefix(d.Name(), ".") && rel != "." {
				return filepath.SkipDir
			}
			return nil
		}
		if banned[strings.ToLower(filepath.Ext(path))] {
			t.Errorf("%s: project automation must be Go", rel)
		}
		if info, err := d.Info(); err == nil && info.Mode()&0o111 != 0 && !strings.HasSuffix(path, ".go") {
			if b, err := os.ReadFile(path); err == nil && strings.HasPrefix(string(b), "#!") {
				t.Errorf("%s: executable script; write it as a Go command", rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
