package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/vinaycharlie01/gocode/port/tools/internal/npmpin"
	"github.com/vinaycharlie01/gocode/port/tools/internal/pnpmlock"
)

// sharedRoots are the packages of the extensions importer (extensions/package.json)
// that the build needs: esbuild, which every esbuild.mts imports, and the
// TypeScript the extensions share at runtime. The rest of its devDependencies
// (@parcel/watcher for --watch, path-browserify for web builds,
// vscode-grammar-updater) are for steps this build does not run.
var sharedRoots = []string{"esbuild", "typescript"}

// nativePackages are installed packages whose install builds a Node addon,
// which Bun runs only for trusted dependencies.
var nativePackages = map[string]bool{"@vscode/fs-copyfile": true}

// target is one importer of a lock, installed into a node_modules folder.
type target struct {
	lock     *pnpmlock.Lock
	importer string   // "extensions/git"
	roots    []string // direct dependencies to install
	into     string   // the folder that gets node_modules
}

func (b *builder) install(ctx context.Context) error {
	lock, err := npmpin.ReadLock(filepath.Join(b.src, "pnpm-lock.yaml"))
	if err != nil {
		return err
	}
	ws, err := os.Open(filepath.Join(b.src, "pnpm-workspace.yaml"))
	if err != nil {
		return fmt.Errorf("open pnpm-workspace.yaml: %w", err)
	}
	extended, err := pnpmlock.ParsePackageExtensions(ws)
	ws.Close()
	if err != nil {
		return err
	}
	buildLock, err := npmpin.ReadLock(filepath.Join(b.src, "build", "pnpm-lock.yaml"))
	if err != nil {
		return err
	}
	targets := []target{
		{lock: lock, importer: "extensions", roots: sharedRoots, into: b.stagedExtensions()},
		{lock: buildLock, importer: ".", roots: []string{"@vscode/vsce"}, into: filepath.Join(b.out, "build", "tools")},
	}
	for _, e := range b.extensions {
		if !e.bundled {
			continue
		}
		for _, sub := range []string{"", "server"} {
			importer := "extensions/" + e.name
			if sub != "" {
				importer += "/" + sub
			}
			roots := productionDependencies(lock, importer)
			if len(roots) > 0 {
				targets = append(targets, target{lock: lock, importer: importer, roots: roots, into: filepath.Join(e.src, sub)})
			}
		}
	}
	return forEach(ctx, b.workers, len(targets), func(ctx context.Context, i int) error {
		t := targets[i]
		if err := b.installTarget(ctx, t, extended); err != nil {
			return fmt.Errorf("%s: %w", t.importer, err)
		}
		return nil
	})
}

// productionDependencies are the dependencies and optional dependencies of
// an importer, the packages its bundle can import.
func productionDependencies(lock *pnpmlock.Lock, importer string) []string {
	var out []string
	for name, d := range lock.Importers[importer] {
		if d.Kind == "dependencies" || d.Kind == "optionalDependencies" {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// installTarget installs the locked closure of t's roots with Bun's hoisted
// linker without peers (upstream sets autoInstallPeers: false), as pnpm's lock resolves it: the direct dependencies at their
// locked versions, the rest pinned through overrides, and the dependencies
// pnpm's packageExtensions add (which Bun has no setting for) as direct
// dependencies at the version the lock gives them. The tree is installed in
// a folder of its own, so that no package.json of upstream is rewritten,
// checked against the lock, and moved into place.
func (b *builder) installTarget(ctx context.Context, t target, extended map[string]map[string]string) error {
	direct := map[string]string{}
	for _, name := range t.roots {
		v, ok := t.lock.VersionIn(t.importer, name)
		if !ok {
			return fmt.Errorf("%s is not in the lock", name)
		}
		direct[name] = v
	}
	closure, overrides, err := npmpin.PinIn(t.lock, t.importer, direct)
	if err != nil {
		return err
	}
	// One flat folder per importer: nested ones would see a parent's node_modules.
	work := filepath.Join(b.out, "build", "install", strings.NewReplacer("/", "__", ".", "_").Replace(t.importer))
	mocks, err := b.fileOverrides(t.lock, closure, overrides, work)
	if err != nil {
		return err
	}
	for _, p := range closure {
		for dep := range extended[p.Name] {
			v, ok := t.lock.DependencyOf(p, dep)
			if !ok {
				return fmt.Errorf("the lock gives %s no %s, which packageExtensions adds", p, dep)
			}
			direct[dep] = v
			delete(overrides, dep)
		}
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	// Peers are left out, as upstream's autoInstallPeers: false does, but
	// the peers pnpm resolved are in the lock (tslib for
	// @vscode/extension-telemetry): a second pass installs those the
	// first left missing as direct dependencies at their locked versions.
	for pass := 1; ; pass++ {
		if err := b.bunInstall(ctx, work, t.importer, direct, overrides); err != nil {
			return err
		}
		missing, err := npmpin.Missing(filepath.Join(work, "node_modules"), closure)
		if err != nil {
			return err
		}
		if len(missing) == 0 || pass == 2 {
			break
		}
		for _, p := range missing {
			direct[p.Name] = p.Version
			delete(overrides, p.Name)
		}
	}
	if err := removeDropped(filepath.Join(work, "node_modules"), t.lock, closure); err != nil {
		return err
	}
	if err := npmpin.CheckInstalled(filepath.Join(work, "node_modules"), append(closure, mocks...)); err != nil {
		return err
	}
	if err := os.MkdirAll(t.into, 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	if err := os.Rename(filepath.Join(work, "node_modules"), filepath.Join(t.into, "node_modules")); err != nil {
		return fmt.Errorf("move node_modules: %w", err)
	}
	slog.Info("installed", "importer", t.importer, "packages", len(closure))
	return nil
}

// command runs an executable with direct arguments, never through a shell,
// and returns its combined output.
func command(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out, nil
}

// forEach runs do for 0..n-1 on at most workers goroutines. The first error
// cancels the rest; forEach returns it after every goroutine has exited.
func forEach(ctx context.Context, workers, n int, do func(context.Context, int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, n) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if err := do(ctx, i); err != nil {
					cancel(err)
				}
			}
		}()
	}
	func() {
		defer close(jobs) // the sender closes
		for i := range n {
			select {
			case jobs <- i:
			case <-ctx.Done():
				return
			}
		}
	}()
	wg.Wait()
	if err := context.Cause(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return ctx.Err()
}

// removeDropped deletes what upstream's overrides remove ("parent>child: -",
// such as pdfjs-dist's native canvas, which the PDF preview's webview does
// not need) and Bun installs anyway: the child and the packages only it
// pulled in, when the lock does not hold them.
func removeDropped(nodeModules string, lock *pnpmlock.Lock, closure []pnpmlock.Package) error {
	locked := map[string]bool{}
	inClosure := map[string]bool{}
	for _, p := range closure {
		locked[p.String()] = true
		inClosure[p.Name] = true
	}
	var queue []string
	for selector, version := range lock.Overrides {
		parent, child, ok := strings.Cut(selector, ">")
		if !ok || version != "-" {
			continue
		}
		if i := strings.LastIndex(parent, "@"); i > 0 {
			parent = parent[:i]
		}
		if inClosure[parent] {
			queue = append(queue, child)
		}
	}
	seen := map[string]bool{}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if seen[name] {
			continue
		}
		seen[name] = true
		folder := filepath.Join(nodeModules, filepath.FromSlash(name))
		data, err := os.ReadFile(filepath.Join(folder, "package.json"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		var m struct {
			Version              string
			Dependencies         map[string]string
			OptionalDependencies map[string]string
		}
		if err := json.Unmarshal(data, &m); err != nil {
			return fmt.Errorf("parse %s: %w", name, err)
		}
		if locked[name+"@"+m.Version] {
			continue
		}
		for dep := range m.Dependencies {
			queue = append(queue, dep)
		}
		for dep := range m.OptionalDependencies {
			queue = append(queue, dep)
		}
		if err := os.RemoveAll(folder); err != nil {
			return fmt.Errorf("remove %s: %w", name, err)
		}
		slog.Info("removed a package upstream's overrides drop", "package", name+"@"+m.Version)
	}
	return nil
}

// fileOverrides adds upstream's overrides that replace a package with a
// folder of the repository ("@azure/msal-node-extensions@5.3.2>keytar:
// file:extensions/microsoft-authentication/packageMocks/keytar") to
// overrides, pointing at the staged copy, and
// returns the packages those folders hold, which the lock lists by path
// rather than by version.
func (b *builder) fileOverrides(lock *pnpmlock.Lock, closure []pnpmlock.Package, overrides map[string]any, work string) ([]pnpmlock.Package, error) {
	names := map[string]bool{}
	packages := map[string]bool{}
	for _, p := range closure {
		packages[p.String()] = true
		names[p.Name] = true
	}
	var mocks []pnpmlock.Package
	for _, selector := range npmpin.SortedKeys(lock.Overrides) {
		rel, ok := strings.CutPrefix(lock.Overrides[selector], "file:")
		if !ok {
			continue
		}
		parent, child, ok := strings.Cut(selector, ">")
		if !ok {
			return nil, fmt.Errorf("override %s: a file: target without a parent is not supported", selector)
		}
		if i := strings.LastIndex(parent, "@"); i > 0 {
			if !packages[parent] {
				continue
			}
			parent = parent[:i]
		}
		if !names[parent] {
			continue
		}
		folder := filepath.Join(b.out, "build", filepath.FromSlash(rel))
		data, err := os.ReadFile(filepath.Join(folder, "package.json"))
		if err != nil {
			return nil, fmt.Errorf("override %s: %w", selector, err)
		}
		var m struct{ Name, Version string }
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("override %s: %w", selector, err)
		}
		// Bun resolves a file: override relative to the installing package.json,
		// refuses an absolute path, and ignores one in nested form (probed with
		// Bun 1.4.4), so it is set by name. That is the same override while
		// the child is nowhere else in the closure, which the lock shows: a
		// package replaced by a folder has no version there.
		if names[child] {
			return nil, fmt.Errorf("override %s: %s is also in the closure at a version", selector, child)
		}
		relFolder, err := filepath.Rel(work, folder)
		if err != nil {
			return nil, fmt.Errorf("override %s: %w", selector, err)
		}
		overrides[child] = "file:" + filepath.ToSlash(relFolder)
		mocks = append(mocks, pnpmlock.Package{Name: m.Name, Version: m.Version})
	}
	return mocks, nil
}

// bunInstall writes the package.json of one install and runs Bun on it.
func (b *builder) bunInstall(ctx context.Context, work, importer string, direct map[string]string, overrides map[string]any) error {
	trusted := []string{}
	for name := range direct {
		if nativePackages[name] {
			trusted = append(trusted, name)
		}
	}
	sort.Strings(trusted)
	manifest, err := json.MarshalIndent(map[string]any{
		"name": "gocode-" + strings.NewReplacer("/", "-", ".", "root").Replace(importer), "private": true,
		"dependencies": direct, "overrides": overrides, "trustedDependencies": trusted,
	}, "", "\t")
	if err != nil {
		return fmt.Errorf("encode package.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(work, "package.json"), manifest, 0o644); err != nil {
		return fmt.Errorf("write package.json: %w", err)
	}
	if out, err := command(ctx, work, b.bun, "install", "--linker", "hoisted", "--omit=peer", "--no-save"); err != nil {
		return fmt.Errorf("bun install: %w\n%s", err, out)
	}
	return nil
}
