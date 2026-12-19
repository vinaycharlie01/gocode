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
// overrides (nested.go). A name the lock holds at
// several versions is pinned under its dependents (pinUnderParents);
// CheckInstalled refuses any version outside the lock that is left.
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
	for name, vs := range versions {
		if _, ok := direct[name]; ok {
			continue
		}
		if _, isParent := nested[name]; isParent {
			continue // an object entry already; its version comes from the parent's range
		}
		if len(vs) == 1 {
			overrides[name] = vs[0]
		}
	}
	unpinned := pinUnderParents(lock, closure, versions, overrides)
	if len(unpinned) > 0 {
		slog.Info("packages the lock holds at several versions that no override pins, checked after install", "packages", strings.Join(unpinned, " "))
	}
	return closure, overrides, nil
}

// pinUnderParents pins each package the closure holds at several versions
// under the packages that depend on it, in npm's nested form, which Bun
// honours ("d3-scale": {".": "4.0.2", "d3-array": "3.2.4"}, probed with Bun
// 1.4.4). A parent whose versions need different children gets a
// key per version (pinEachVersion); it returns the pins it could not
// place, as name>child. Upstream's own nested overrides win.
func pinUnderParents(lock *pnpmlock.Lock, closure []pnpmlock.Package, versions map[string][]string, overrides map[string]any) []string {
	pins := map[string]map[string]string{}
	byVersion := map[string]map[string]string{} // parent@version to child to version
	conflict := map[string]bool{}
	for _, p := range closure {
		for dep, v := range lock.Dependencies(p) {
			if len(versions[dep]) < 2 {
				continue
			}
			if byVersion[p.String()] == nil {
				byVersion[p.String()] = map[string]string{}
			}
			byVersion[p.String()][dep] = v
			if pins[p.Name] == nil {
				pins[p.Name] = map[string]string{}
			}
			if prev, ok := pins[p.Name][dep]; ok && prev != v {
				conflict[p.Name+">"+dep] = true
			}
			pins[p.Name][dep] = v
		}
	}
	var unpinned []string
	for _, parent := range SortedKeys(pins) {
		children := map[string]string{}
		switch o := overrides[parent].(type) {
		case string:
			children["."] = o
		case map[string]string:
			children = o
		}
		for dep, v := range pins[parent] {
			if conflict[parent+">"+dep] {
				if !pinEachVersion(parent, dep, versions[parent], byVersion, overrides) {
					unpinned = append(unpinned, parent+">"+dep)
				}
				continue
			}
			if _, ok := children[dep]; !ok {
				children[dep] = v
			}
		}
		if len(children) > 0 {
			overrides[parent] = children
		}
	}
	sort.Strings(unpinned)
	return unpinned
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

// pinEachVersion pins child under each version of parent with a versioned
// override key ("d3-array@3.2.4": {"internmap": "2.0.3"}), which Bun 1.4.4
// honours (probed), for a parent whose versions need different children. It
// reports false when a key is taken by a value it cannot merge with.
func pinEachVersion(parent, child string, parentVersions []string, byVersion map[string]map[string]string, overrides map[string]any) bool {
	for _, pv := range parentVersions {
		key := parent + "@" + pv
		v, ok := byVersion[key][child]
		if !ok {
			continue
		}
		existing, taken := overrides[key]
		children, isMap := existing.(map[string]string)
		if taken && !isMap {
			return false
		}
		if children == nil {
			children = map[string]string{}
		}
		children[child] = v
		overrides[key] = children
	}
	return true
}

// Missing returns the required packages of closure that are not installed
// under nodeModules.
func Missing(nodeModules string, closure []pnpmlock.Package) ([]pnpmlock.Package, error) {
	installed, err := installedPackages(nodeModules)
	if err != nil {
		return nil, err
	}
	var out []pnpmlock.Package
	for _, p := range closure {
		if !p.Optional && !installed[p.String()] {
			out = append(out, p)
		}
	}
	return out, nil
}
