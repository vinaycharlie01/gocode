// Package npmpin installs npm packages at the exact versions of a pnpm lock:
// it turns the lock into a package.json with overrides that Bun or npm honour,
// and checks the installed tree against the lock afterwards.
package npmpin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vinaycharlie01/gocode/port/tools/internal/pnpmlock"
)

func ReadLock(path string) (*pnpmlock.Lock, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open lock: %w", err)
	}
	defer f.Close()
	lock, err := pnpmlock.Parse(f)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return lock, nil
}

// Pin returns the locked closure of the root importer's direct dependencies and the
// overrides that pin it: one per package name that the closure holds at a
// single version and that is not itself direct, plus upstream's nested
// overrides (nested.go). Bun's overrides apply by
// name to the whole tree, so a name the lock holds at several versions cannot
// be pinned this way; those are left to their ranges and checkInstalled
// still refuses any version outside the lock.
func Pin(lock *pnpmlock.Lock, direct map[string]string) ([]pnpmlock.Package, map[string]any, error) {
	return PinIn(lock, ".", direct)
}

// PinIn is Pin for the importer at path ("extensions/git").
func PinIn(lock *pnpmlock.Lock, importer string, direct map[string]string) ([]pnpmlock.Package, map[string]any, error) {
	closure, err := lock.ClosureOf(importer, SortedKeys(direct))
	if err != nil {
		return nil, nil, fmt.Errorf("lock closure: %w", err)
	}
	versions := map[string][]string{}
	for _, p := range closure {
		versions[p.Name] = append(versions[p.Name], p.Version)
	}
	overrides := map[string]any{}
	nested := nestedOverrides(lock, closure)
	for parent, children := range nested {
		overrides[parent] = children
	}
	var several []string
	for name, vs := range versions {
		if _, ok := direct[name]; ok {
			continue
		}
		if _, isParent := nested[name]; isParent {
			continue // an object entry already; its version comes from the parent's range
		}
		if len(vs) == 1 {
			overrides[name] = vs[0]
		} else {
			several = append(several, name+"@"+strings.Join(vs, ","))
		}
	}
	if len(several) > 0 {
		sort.Strings(several)
		slog.Info("packages the lock holds at several versions, checked after install", "packages", strings.Join(several, " "))
	}
	return closure, overrides, nil
}

// ErrNotLocked marks an installed tree that differs from upstream's lock.
var ErrNotLocked = errors.New("installed packages differ from upstream's pnpm-lock.yaml")

// checkInstalled reads every package.json directly under a node_modules
// folder (scoped and nested ones included) and fails when a package is
// installed at a version the lock does not resolve, or when a package the
// lock requires is missing. Optional packages (platform addons) may be
// missing.
func CheckInstalled(nodeModules string, closure []pnpmlock.Package) error {
	installed, err := installedPackages(nodeModules)
	if err != nil {
		return err
	}
	locked := map[string]bool{}
	for _, p := range closure {
		locked[p.String()] = true
	}
	var extra, missing []string
	for id := range installed {
		if !locked[id] {
			extra = append(extra, id)
		}
	}
	for _, p := range closure {
		if !p.Optional && !installed[p.String()] {
			missing = append(missing, p.String())
		}
	}
	if len(extra) == 0 && len(missing) == 0 {
		slog.Info("installed packages match upstream's lock", "packages", len(installed))
		return nil
	}
	sort.Strings(extra)
	sort.Strings(missing)
	return fmt.Errorf("%w: not in the lock: [%s]; missing: [%s]", ErrNotLocked, strings.Join(extra, " "), strings.Join(missing, " "))
}

// installedPackages returns name@version of every installed package.
func installedPackages(nodeModules string) (map[string]bool, error) {
	out := map[string]bool{}
	err := filepath.WalkDir(nodeModules, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() || path == nodeModules {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			return fs.SkipDir // .bin, .cache
		}
		parent := filepath.Base(filepath.Dir(path))
		isPackage := parent == "node_modules" && !strings.HasPrefix(name, "@") ||
			strings.HasPrefix(parent, "@") && filepath.Base(filepath.Dir(filepath.Dir(path))) == "node_modules"
		if !isPackage {
			return nil
		}
		manifest := filepath.Join(path, "package.json")
		if _, err := os.Stat(manifest); errors.Is(err, fs.ErrNotExist) {
			// node-gyp leaves makefiles in folders such as
			// @vscode/node-addon-api; a package that lost its manifest
			// shows up as missing below.
			slog.Debug("folder without package.json in node_modules", "path", path)
			return nil
		}
		id, err := packageID(manifest)
		if err != nil {
			return err
		}
		out[id] = true
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read installed packages: %w", err)
	}
	return out, nil
}

func packageID(manifest string) (string, error) {
	b, err := os.ReadFile(manifest)
	if err != nil {
		return "", fmt.Errorf("read package manifest: %w", err)
	}
	var pkg struct{ Name, Version string }
	if err := json.Unmarshal(b, &pkg); err != nil {
		return "", fmt.Errorf("parse %s: %w", manifest, err)
	}
	if pkg.Name == "" || pkg.Version == "" {
		return "", fmt.Errorf("%s has no name or version", manifest)
	}
	return pkg.Name + "@" + pkg.Version, nil
}

func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
