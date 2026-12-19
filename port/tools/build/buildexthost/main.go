// Command buildexthost bundles VS Code's own extension host into out-exthost/
// for GoCode to start on Bun (or Node, the control runtime).
//
// It copies upstream src/ to out-exthost/build/src, applies
// port/patches/src-*.patch there, adds the entry src/bootstrap-exthost.ts,
// inlines product.json (port/product.json over upstream's) and package.json
// into bootstrap-meta.ts as upstream's build does, and bundles the entry with
// `bun build` into out-exthost/out, leaving npm packages external. The packages the bundle imports
// are then installed into out-exthost/node_modules at the exact versions of
// upstream's pnpm-lock.yaml, and the installed tree is checked against it.
// The upstream checkout is never written.
//
// Run from the repository root: go run ./port/tools/build/buildexthost
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/vinaycharlie01/gocode/internal/base/jsonc"
	"github.com/vinaycharlie01/gocode/internal/upstream"
	"github.com/vinaycharlie01/gocode/port/tools/internal/npmpin"
)

// entry does for the host what upstream's bootstrap-fork.ts and
// bootstrap-esm.ts do (src/bootstrap-esm.ts sets the same globals), without
// Electron's ASAR support and crash reporter. NLS messages are not loaded, so
// the host shows English, as upstream does without a language pack.
const entry = `/*---------------------------------------------------------------------------------------------
 *  Copyright (c) Microsoft Corporation. All rights reserved.
 *  Licensed under the MIT License. See License.txt in the project root for license information.
 *--------------------------------------------------------------------------------------------*/

// Entry of GoCode's extension host bundle, written by port/tools/build/buildexthost.
import { product, pkg } from './bootstrap-meta.js';
import { removeGlobalNodeJsModuleLookupPaths } from './bootstrap-node.js';

globalThis._VSCODE_PRODUCT_JSON = { ...product };
globalThis._VSCODE_PACKAGE_JSON = { ...pkg };
globalThis._VSCODE_FILE_ROOT = import.meta.dirname;

removeGlobalNodeJsModuleLookupPaths();

await import('./vs/workbench/api/node/extensionHostProcess.js');
`

func main() {
	out := flag.String("out", "out-exthost", "output directory")
	bun := flag.String("bun", "bun", "the bun executable")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err := run(ctx, *out, *bun); err != nil {
		slog.Error("buildexthost failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out, bun string) error {
	src, err := upstream.Source()
	if err != nil {
		return err
	}
	build := filepath.Join(out, "build")
	if err := os.RemoveAll(out); err != nil {
		return fmt.Errorf("clean %s: %w", out, err)
	}
	start := time.Now()
	if err := copyTree(filepath.Join(src, "src"), filepath.Join(build, "src")); err != nil {
		return err
	}
	slog.Info("copied upstream src", "seconds", time.Since(start).Seconds())
	patches, err := filepath.Glob("port/patches/src-*.patch")
	if err != nil {
		return fmt.Errorf("list patches: %w", err)
	}
	sort.Strings(patches)
	for _, p := range patches {
		abs, err := filepath.Abs(p)
		if err != nil {
			return fmt.Errorf("patch path: %w", err)
		}
		if err := applyPatch(ctx, build, abs); err != nil {
			return fmt.Errorf("apply %s: %w", p, err)
		}
	}
	if err := os.WriteFile(filepath.Join(build, "src", "bootstrap-exthost.ts"), []byte(entry), 0o644); err != nil {
		return fmt.Errorf("write entry: %w", err)
	}
	if _, err := inlineMeta(src, build); err != nil {
		return err
	}
	if err := command(ctx, ".", bun, "build", filepath.Join(build, "src", "bootstrap-exthost.ts"), "--target=node", "--format=esm", "--packages=external", "--outdir="+filepath.Join(out, "out")); err != nil {
		return fmt.Errorf("bundle: %w", err)
	}
	return installPackages(ctx, src, out, bun)
}

func copyTree(from, to string) error {
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFile(path, target)
	})
	if err != nil {
		return fmt.Errorf("copy %s: %w", from, err)
	}
	return nil
}

func copyFile(from, to string) (err error) {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	outFile, err := os.Create(to)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, outFile.Close()) }()
	_, err = io.Copy(outFile, in)
	return err
}

func readJSON(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read json: %w", err)
	}
	var v map[string]any
	if err := jsonc.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}

// inlineMeta replaces the build placeholders of src/bootstrap-meta.ts.
func inlineMeta(src, build string) (map[string]any, error) {
	product, err := readJSON(filepath.Join(src, "product.json"))
	if err != nil {
		return nil, err
	}
	overlay, err := readJSON("port/product.json")
	if err != nil {
		return nil, err
	}
	for k, v := range overlay {
		product[k] = v
	}
	pkg, err := readJSON(filepath.Join(src, "package.json"))
	if err != nil {
		return nil, err
	}
	meta := filepath.Join(build, "src", "bootstrap-meta.ts")
	content, err := os.ReadFile(meta)
	if err != nil {
		return nil, fmt.Errorf("read bootstrap-meta: %w", err)
	}
	for marker, value := range map[string]any{"BUILD_INSERT_PRODUCT_CONFIGURATION": product, "BUILD_INSERT_PACKAGE_CONFIGURATION": pkg} {
		placeholder := []byte(fmt.Sprintf("{ %s: '%s' }", marker, marker))
		if !bytes.Contains(content, placeholder) {
			return nil, fmt.Errorf("%s: no %s", meta, placeholder)
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("encode %s: %w", marker, err)
		}
		content = bytes.Replace(content, placeholder, encoded, 1)
	}
	if err := os.WriteFile(meta, content, 0o644); err != nil {
		return nil, fmt.Errorf("write bootstrap-meta: %w", err)
	}
	return pkg, nil
}

// bare matches the package of a static or dynamic import or a require of a
// bare specifier in the bundle.
// Bun renames require (require6), so any identifier ending in "require" plus
// digits counts. importAMDNodeModule loads UMD packages (amdX.ts) from
// node_modules beside the bundle's folder (network.ts nodeModulesPath).
var bare = regexp.MustCompile(`(?:from\s*|import\s*\(\s*|require\d*\s*\(\s*|import\s+|importAMDNodeModule\(\s*)["']((?:@[\w.-]+/)?[\w@][\w.-]*)(?:/[^"']*)?["']`)

// installPackages writes out-exthost/package.json with the packages the bundle
// imports, pinned to the exact versions upstream's pnpm-lock.yaml resolves,
// with the packages they pull in pinned through overrides, installs them, and
// checks the installed tree against the lock (port/tools/internal/npmpin).
func installPackages(ctx context.Context, src, out, bun string) error {
	lock, err := npmpin.ReadLock(filepath.Join(src, "pnpm-lock.yaml"))
	if err != nil {
		return err
	}
	bundle, err := os.ReadFile(filepath.Join(out, "out", "bootstrap-exthost.js"))
	if err != nil {
		return fmt.Errorf("read bundle: %w", err)
	}
	deps := map[string]string{}
	unknown := map[string]bool{}
	for _, m := range bare.FindAllSubmatch(bundle, -1) {
		name := string(m[1])
		if strings.HasPrefix(name, "node:") || isBuiltin(name) || name == "vscode" || name == "electron" {
			continue
		}
		if v, ok := lock.Version(name); ok {
			deps[name] = v
		} else {
			unknown[name] = true
		}
	}
	if len(unknown) > 0 {
		slog.Warn("bundle imports packages upstream's lock does not list", "packages", strings.Join(npmpin.SortedKeys(unknown), " "))
	}
	closure, overrides, err := npmpin.Pin(lock, deps)
	if err != nil {
		return err
	}
	// Native packages build their addon in a postinstall, which Bun runs only
	// for trusted dependencies.
	var trusted []string
	for name := range deps {
		if nativePackages[name] {
			trusted = append(trusted, name)
		}
	}
	sort.Strings(trusted)
	manifest, err := json.MarshalIndent(map[string]any{"name": "gocode-exthost", "private": true, "type": "module", "dependencies": deps, "overrides": overrides, "trustedDependencies": trusted}, "", "\t")
	if err != nil {
		return fmt.Errorf("encode package.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(out, "package.json"), manifest, 0o644); err != nil {
		return fmt.Errorf("write package.json: %w", err)
	}
	slog.Info("installing extension host packages", "direct", len(deps), "locked", len(closure), "overrides", len(overrides))
	if err := command(ctx, out, bun, "install", "--no-save"); err != nil {
		return fmt.Errorf("install packages: %w", err)
	}
	return npmpin.CheckInstalled(filepath.Join(out, "node_modules"), closure)
}

var builtins = map[string]bool{}

func init() {
	for _, n := range strings.Fields("assert async_hooks buffer child_process cluster console constants crypto dgram diagnostics_channel dns domain events fs http http2 https inspector module net os path perf_hooks process punycode querystring readline repl stream string_decoder sys timers tls trace_events tty url util v8 vm wasi worker_threads zlib") {
		builtins[n] = true
	}
}

func isBuiltin(name string) bool { return builtins[name] }

// command runs an executable with direct arguments, never through a shell.
// applyPatch applies one patch to the tree in dir. Inside the GoCode checkout
// git apply would resolve paths against the repository and skip every file
// outside the current directory without failing, so repository discovery
// stops at dir's parent; a "Skipped patch" line still fails the build.
func applyPatch(ctx context.Context, dir, patch string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("patch dir: %w", err)
	}
	cmd := exec.CommandContext(ctx, "git", "apply", "--verbose", "-p1", patch)
	cmd.Dir = abs
	cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(abs))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git apply: %w\n%s", err, out)
	}
	if strings.Contains(string(out), "Skipped patch") {
		return fmt.Errorf("git apply skipped files:\n%s", out)
	}
	return nil
}

func command(ctx context.Context, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

// nativePackages are the packages the bundle imports whose install compiles a
// Node addon with node-gyp (upstream builds them the same way, build/npm).
var nativePackages = map[string]bool{
	"@vscode/spdlog":               true,
	"@vscode/native-watchdog":      true,
	"@vscode/windows-process-tree": true,
	"kerberos":                     true,
}
