// Command buildextensions builds and packages VS Code's built-in extensions
// into out-extensions/extensions, the folder GoCode scans as the built-in
// extensions, as upstream's product build lays them out in
// resources/app/extensions (build/lib/extensions.ts packageAllLocalExtensionsStream):
//
//   - every extension in upstream/extensions except excludedExtensions;
//   - an extension with an esbuild.mts is bundled by running that script (with
//     Bun, where upstream runs it with Node) after its npm packages are
//     installed at the exact versions of upstream's pnpm-lock.yaml; its
//     package.json loses scripts, dependencies and devDependencies and its
//     main points at dist/ (fromLocal);
//   - the files of each extension are the ones `vsce ls` lists, upstream's own
//     vsce at the version of build/pnpm-lock.yaml, with the packaged native
//     dependencies of packagedDependenciesByExtension (fromLocalEsbuild);
//   - JSON and .code-snippets files are minified (minifyExtensionResources),
//     .sh files are made executable, and the TypeScript the extensions share
//     goes to extensions/node_modules/typescript (getSharedExtensionDependencyFolders).
//
// Everything is staged under out-extensions/build; the upstream checkout is
// never written.
//
// Run from the repository root: go run ./port/tools/build/buildextensions
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/vinaycharlie01/gocode/internal/upstream"
)

// excludedExtensions is the list of build/lib/extensions.ts that the product
// does not ship (TestExcludedExtensionsMatchUpstream reads it).
var excludedExtensions = []string{
	"copilot",
	"vscode-api-tests",
	"vscode-colorize-tests",
	"vscode-colorize-perf-tests",
	"vscode-test-resolver",
	"ms-vscode.node-debug",
	"ms-vscode.node-debug2",
}

// packagedDependencies is packagedDependenciesByExtension of
// build/lib/extensions.ts without copilot, which is not shipped here: the
// packages an esbuild extension keeps external and ships in node_modules.
var packagedDependencies = map[string][]string{
	"git": {"@vscode/fs-copyfile"},
}

type extension struct {
	name    string
	src     string // the staged copy, built in place
	bundled bool   // has an esbuild.mts
}

func main() {
	out := flag.String("out", "out-extensions", "output directory")
	bun := flag.String("bun", "bun", "the bun executable")
	workers := flag.Int("workers", runtime.GOMAXPROCS(0), "extensions installed, built or packaged at once")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
	defer cancel()
	if err := run(ctx, *out, *bun, *workers); err != nil {
		slog.Error("buildextensions failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out, bun string, workers int) error {
	src, err := upstream.Source()
	if err != nil {
		return err
	}
	if workers < 1 {
		workers = 1
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return fmt.Errorf("output path: %w", err)
	}
	if err := os.RemoveAll(out); err != nil {
		return fmt.Errorf("clean %s: %w", out, err)
	}
	b := &builder{src: src, out: out, bun: bun, workers: workers}
	steps := []struct {
		name string
		do   func(context.Context) error
	}{
		{"stage", b.stage},
		{"install", b.install},
		{"bundle", b.bundle},
		{"package", b.pack},
	}
	for _, s := range steps {
		start := time.Now()
		if err := s.do(ctx); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		slog.Info("done", "step", s.name, "seconds", time.Since(start).Round(time.Millisecond).Seconds())
	}
	return nil
}

type builder struct {
	src, out, bun string
	workers       int
	extensions    []extension
}

func (b *builder) stagedExtensions() string { return filepath.Join(b.out, "build", "extensions") }
func (b *builder) packaged() string         { return filepath.Join(b.out, "extensions") }

// shipped lists the extensions upstream's product ships from
// upstream/extensions, sorted by name.
func shipped(src string) ([]string, error) {
	manifests, err := filepath.Glob(filepath.Join(src, "extensions", "*", "package.json"))
	if err != nil {
		return nil, fmt.Errorf("list extensions: %w", err)
	}
	excluded := map[string]bool{}
	for _, n := range excludedExtensions {
		excluded[n] = true
	}
	var names []string
	for _, m := range manifests {
		name := filepath.Base(filepath.Dir(m))
		if !excluded[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}
