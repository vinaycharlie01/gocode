// Package pnpmlock reads the parts of a pnpm lockfile (lockfileVersion 9.0)
// that the port needs to install upstream's npm packages at upstream's exact
// versions: the root importer's dependencies, the snapshots graph and the
// overrides.
//
// Upstream: pnpm-lock.yaml at the root of microsoft/vscode@1.151.0. pnpm
// writes it deterministically with two-space indentation, one key per line
// and single-quoted strings where needed, so a line reader of that subset is
// enough; a line outside it is an error, never skipped.
package pnpmlock

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Lock is the last document of a pnpm lockfile.
type Lock struct {
	// Importers maps an importer path ("." for the root) to its resolved
	// dependencies, by package name, of every dependency kind.
	Importers map[string]map[string]Dependency
	// Snapshots maps a snapshot key ("name@version" with an optional peer
	// suffix in parentheses) to its dependencies.
	Snapshots map[string]Snapshot
	// Overrides is the root overrides table, selector to version.
	Overrides map[string]string
}

// Dependency is one importer dependency.
type Dependency struct {
	Specifier string // the range in package.json, "^7.30.5"
	Version   string // the resolved version, "7.30.5", or a reference such as "link:../x"
	Kind      string // dependencies, devDependencies or optionalDependencies
}

// Snapshot is one resolved package in the graph.
type Snapshot struct {
	Dependencies         map[string]string // name to version reference
	OptionalDependencies map[string]string
	Optional             bool // installed only as some package's optional dependency
}

// ErrSyntax marks a line outside the subset this reader accepts.
var ErrSyntax = errors.New("pnpm-lock: unexpected line")

// Parse reads a lockfile. When the file holds several YAML documents (pnpm
// writes its own package manager pin first), the last one is the lock.
func Parse(r io.Reader) (*Lock, error) {
	p := &parser{lock: newLock()}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for n := 1; sc.Scan(); n++ {
		if err := p.line(sc.Text()); err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read pnpm-lock: %w", err)
	}
	if !p.sawVersion {
		return nil, fmt.Errorf("%w: no lockfileVersion", ErrSyntax)
	}
	return p.lock, nil
}

func newLock() *Lock {
	return &Lock{Importers: map[string]map[string]Dependency{}, Snapshots: map[string]Snapshot{}, Overrides: map[string]string{}}
}

type parser struct {
	lock       *Lock
	sawVersion bool
	section    string // top-level key
	key        string // two-space key: importer path or snapshot key
	kind       string // four-space key: dependency kind
	dep        string // six-space key: importer dependency name
}

func (p *parser) line(s string) error {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	if s == "---" {
		p.lock, p.sawVersion, p.section = newLock(), false, ""
		return nil
	}
	indent := len(s) - len(strings.TrimLeft(s, " "))
	k, v, ok := splitKey(strings.TrimLeft(s, " "))
	if indent == 0 {
		if !ok {
			return fmt.Errorf("%w: %q", ErrSyntax, s)
		}
		p.section, p.key, p.kind, p.dep = k, "", "", ""
		if k == "lockfileVersion" {
			if v != "9.0" {
				return fmt.Errorf("pnpm-lock: lockfileVersion %q, want 9.0", v)
			}
			p.sawVersion = true
		}
		return nil
	}
	switch p.section {
	case "importers":
		return p.importer(indent, k, v, ok, s)
	case "snapshots":
		return p.snapshot(indent, k, v, ok, s)
	case "overrides":
		if indent != 2 || !ok || v == "" {
			return fmt.Errorf("%w: %q", ErrSyntax, s)
		}
		p.lock.Overrides[k] = v
	}
	// Other sections (settings, packages, patchedDependencies, ...) are not
	// needed here.
	return nil
}

func (p *parser) importer(indent int, k, v string, ok bool, s string) error {
	if !ok {
		return fmt.Errorf("%w: %q", ErrSyntax, s)
	}
	deps := p.lock.Importers[p.key]
	switch indent {
	case 2:
		p.key, p.kind = k, ""
		if p.lock.Importers[k] == nil {
			p.lock.Importers[k] = map[string]Dependency{}
		}
	case 4:
		p.kind = k
	case 6:
		if p.kind == "" || deps == nil {
			return fmt.Errorf("%w: dependency outside a kind: %q", ErrSyntax, s)
		}
		p.dep = k
		deps[k] = Dependency{Kind: p.kind}
	case 8:
		d, found := deps[p.dep]
		if !found {
			return fmt.Errorf("%w: field outside a dependency: %q", ErrSyntax, s)
		}
		switch k {
		case "specifier":
			d.Specifier = v
		case "version":
			d.Version = v
		}
		deps[p.dep] = d
	default:
		return fmt.Errorf("%w: %q", ErrSyntax, s)
	}
	return nil
}

func (p *parser) snapshot(indent int, k, v string, ok bool, s string) error {
	if !ok {
		// "transitivePeerDependencies" lists items; nothing else does.
		if indent == 6 && strings.HasPrefix(strings.TrimLeft(s, " "), "- ") && p.kind == "transitivePeerDependencies" {
			return nil
		}
		return fmt.Errorf("%w: %q", ErrSyntax, s)
	}
	switch indent {
	case 2:
		if v != "" && v != "{}" {
			return fmt.Errorf("%w: %q", ErrSyntax, s)
		}
		p.key, p.kind = k, ""
		p.lock.Snapshots[k] = Snapshot{}
	case 4:
		snap, found := p.lock.Snapshots[p.key]
		if !found {
			return fmt.Errorf("%w: field outside a snapshot: %q", ErrSyntax, s)
		}
		p.kind = k
		switch k {
		case "optional":
			snap.Optional = v == "true"
		case "dependencies":
			snap.Dependencies = map[string]string{}
		case "optionalDependencies":
			snap.OptionalDependencies = map[string]string{}
		}
		p.lock.Snapshots[p.key] = snap
	case 6:
		snap := p.lock.Snapshots[p.key]
		switch p.kind {
		case "dependencies":
			snap.Dependencies[k] = v
		case "optionalDependencies":
			snap.OptionalDependencies[k] = v
		case "transitivePeerDependencies":
		default:
			return fmt.Errorf("%w: %q under %q", ErrSyntax, s, p.kind)
		}
	default:
		return fmt.Errorf("%w: %q", ErrSyntax, s)
	}
	return nil
}

// splitKey splits "key: value" or "key:" with pnpm's quoting.
func splitKey(s string) (key, value string, ok bool) {
	var rest string
	if strings.HasPrefix(s, "'") {
		end := closingQuote(s)
		if end < 0 {
			return "", "", false
		}
		key, rest = unquote(s[:end+1]), s[end+1:]
	} else {
		// A plain key may hold a colon ("keytar@file:extensions/..."); the
		// separator is the first ": ", or a colon ending the line.
		i := strings.Index(s, ": ")
		if i < 0 {
			if !strings.HasSuffix(s, ":") {
				return "", "", false
			}
			i = len(s) - 1
		}
		key, rest = s[:i], s[i:]
	}
	if !strings.HasPrefix(rest, ":") {
		return "", "", false
	}
	return key, unquote(strings.TrimSpace(rest[1:])), true
}

// closingQuote returns the index of the quote that closes s[0], where ”
// is an escaped quote.
func closingQuote(s string) int {
	for i := 1; i < len(s); i++ {
		if s[i] != '\'' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '\'' {
			i++
			continue
		}
		return i
	}
	return -1
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

// Package is one installed package: a name and an exact version.
type Package struct {
	Name, Version string
	Optional      bool // reached only through optional dependencies
}

func (p Package) String() string { return p.Name + "@" + p.Version }

// Closure returns every package the root importer's dependencies named in
// roots pull in, through the snapshots graph, sorted by name and version.
// A package reached through a required path is not Optional even when it is
// also reached through an optional one.
func (l *Lock) Closure(roots []string) ([]Package, error) {
	return l.ClosureOf(".", roots)
}

// ClosureOf is Closure for the importer at path ("extensions/git").
func (l *Lock) ClosureOf(importer string, roots []string) ([]Package, error) {
	root := l.Importers[importer]
	if root == nil {
		return nil, fmt.Errorf("pnpm-lock: no importer %q", importer)
	}
	optional := map[string]bool{} // snapshot key to "reached only optionally"
	type item struct {
		key string
		opt bool
	}
	var queue []item
	for _, name := range roots {
		d, ok := root[name]
		if !ok {
			return nil, fmt.Errorf("pnpm-lock: %s is not a dependency of %s", name, importer)
		}
		key, ok := snapshotKey(name, d.Version)
		if !ok {
			continue
		}
		queue = append(queue, item{key, d.Kind == "optionalDependencies"})
	}
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		if was, seen := optional[it.key]; seen && (!was || it.opt) {
			continue
		}
		optional[it.key] = it.opt
		snap, ok := l.Snapshots[it.key]
		if !ok {
			return nil, fmt.Errorf("pnpm-lock: no snapshot %s", it.key)
		}
		for name, ref := range snap.Dependencies {
			if key, ok := snapshotKey(name, ref); ok {
				queue = append(queue, item{key, it.opt})
			}
		}
		for name, ref := range snap.OptionalDependencies {
			if key, ok := snapshotKey(name, ref); ok {
				queue = append(queue, item{key, true})
			}
		}
	}
	byPackage := map[Package]bool{}
	for key, opt := range optional {
		name, version := splitPackage(key)
		pkg := Package{Name: name, Version: version}
		if prev, seen := byPackage[pkg]; seen {
			opt = opt && prev
		}
		byPackage[pkg] = opt
	}
	out := make([]Package, 0, len(byPackage))
	for pkg, opt := range byPackage {
		pkg.Optional = opt
		out = append(out, pkg)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Version < out[j].Version
	})
	return out, nil
}

// snapshotKey turns a dependency reference into a snapshot key. A plain
// version gives name@version; an alias ("string-width@4.2.3") is already a
// key. Links and local files have no snapshot.
func snapshotKey(name, ref string) (string, bool) {
	if ref == "" || strings.HasPrefix(ref, "link:") || strings.HasPrefix(ref, "file:") {
		return "", false
	}
	if i := strings.LastIndex(stripPeers(ref), "@"); i > 0 {
		return ref, true
	}
	return name + "@" + ref, true
}

// splitPackage splits a snapshot key into name and version, without the
// peer suffix.
func splitPackage(key string) (name, version string) {
	key = stripPeers(key)
	i := strings.LastIndex(key, "@")
	if i <= 0 {
		return key, ""
	}
	return key[:i], key[i+1:]
}

func stripPeers(s string) string {
	if i := strings.Index(s, "("); i >= 0 {
		return s[:i]
	}
	return s
}

// Version returns the exact version pnpm resolved for a root dependency.
func (l *Lock) Version(name string) (string, bool) {
	d, ok := l.Importers["."][name]
	if !ok {
		return "", false
	}
	return stripPeers(d.Version), true
}

// VersionIn returns the exact version pnpm resolved for a dependency of the
// importer at path.
func (l *Lock) VersionIn(importer, name string) (string, bool) {
	d, ok := l.Importers[importer][name]
	if !ok {
		return "", false
	}
	return stripPeers(d.Version), true
}

// DependencyOf returns the version the lock resolves for dependency dep of
// the installed package pkg, whatever its peer suffix.
func (l *Lock) DependencyOf(pkg Package, dep string) (string, bool) {
	for key, snap := range l.Snapshots {
		if stripPeers(key) != pkg.String() {
			continue
		}
		for _, deps := range []map[string]string{snap.Dependencies, snap.OptionalDependencies} {
			if ref, ok := deps[dep]; ok {
				if k, ok := snapshotKey(dep, ref); ok {
					_, version := splitPackage(k)
					return version, true
				}
			}
		}
	}
	return "", false
}

// Dependencies returns the dependencies and optional dependencies the lock
// resolves for pkg, name to version, over all its peer variants. An alias
// ("string-width-cjs: string-width@4.2.3") is left out: it installs under
// another name than the package it resolves to.
func (l *Lock) Dependencies(pkg Package) map[string]string {
	out := map[string]string{}
	for key, snap := range l.Snapshots {
		if stripPeers(key) != pkg.String() {
			continue
		}
		for _, deps := range []map[string]string{snap.Dependencies, snap.OptionalDependencies} {
			for name, ref := range deps {
				k, ok := snapshotKey(name, ref)
				if !ok {
					continue
				}
				dep, version := splitPackage(k)
				if dep == name {
					out[name] = version
				}
			}
		}
	}
	return out
}
