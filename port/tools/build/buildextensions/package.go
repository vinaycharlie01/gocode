package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/vinaycharlie01/gocode/port/tools/internal/jsjson"
)

// bundle runs the esbuild.mts of every bundled extension in its staged
// folder, as fromLocalEsbuild runs it with cwd set to the extension.
func (b *builder) bundle(ctx context.Context) error {
	var bundled []extension
	for _, e := range b.extensions {
		if e.bundled {
			bundled = append(bundled, e)
		}
	}
	return forEach(ctx, b.workers, len(bundled), func(ctx context.Context, i int) error {
		e := bundled[i]
		out, err := command(ctx, e.src, b.bun, "esbuild.mts")
		if err != nil {
			return fmt.Errorf("%s: %w\n%s", e.name, err, out)
		}
		if bytes.Contains(out, []byte("[ERROR]")) {
			return fmt.Errorf("%s: esbuild reported errors\n%s", e.name, out)
		}
		return nil
	})
}

// pack writes every extension to out/extensions with the files vsce lists,
// then the TypeScript the extensions share.
func (b *builder) pack(ctx context.Context) error {
	vsce := filepath.Join(b.out, "build", "tools", "node_modules", "@vscode", "vsce", "vsce")
	var files atomic.Int64
	err := forEach(ctx, b.workers, len(b.extensions), func(ctx context.Context, i int) error {
		e := b.extensions[i]
		n, err := b.packExtension(ctx, vsce, e)
		if err != nil {
			return fmt.Errorf("%s: %w", e.name, err)
		}
		files.Add(int64(n))
		return nil
	})
	if err != nil {
		return err
	}
	n, err := b.packSharedTypeScript()
	if err != nil {
		return err
	}
	slog.Info("packaged", "extensions", len(b.extensions), "files", files.Load()+int64(n))
	return nil
}

func (b *builder) packExtension(ctx context.Context, vsce string, e extension) (int, error) {
	cmd := exec.CommandContext(ctx, b.bun, vsce, "ls", "--no-dependencies")
	cmd.Dir = e.src
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	listing, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("vsce ls: %w\n%s", err, stderr.Bytes())
	}
	type file struct{ rel, local string }
	var list []file
	for _, line := range strings.Split(string(listing), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			list = append(list, file{line, filepath.Join(e.src, filepath.FromSlash(line))})
		}
	}
	isPackaged, err := vscodeignoreFilter(e.src)
	if err != nil {
		return 0, err
	}
	for _, dep := range packagedDependencies[e.name] {
		folder, err := findPackageFolder(e.src, dep)
		if err != nil {
			return 0, err
		}
		err = filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "node_modules" && p != folder {
					return fs.SkipDir // the package's own build-time dependencies
				}
				return nil
			}
			rel, err := filepath.Rel(folder, p)
			if err != nil {
				return err
			}
			filePath := path.Join("node_modules", dep, filepath.ToSlash(rel))
			parts := strings.Split(filePath, "/")
			// Upstream leaves out the non-.node files of build folders (Makefiles
			// and other timestamped node-gyp output).
			if contains(parts, "build") && !strings.HasSuffix(filePath, ".node") {
				return nil
			}
			if isPackaged(filePath) {
				list = append(list, file{filePath, p})
			}
			return nil
		})
		if err != nil {
			return 0, fmt.Errorf("packaged dependency %s: %w", dep, err)
		}
	}
	dest := filepath.Join(b.packaged(), e.name)
	for _, f := range list {
		if err := b.writePackaged(f.local, filepath.Join(dest, filepath.FromSlash(f.rel)), f.rel, e.bundled); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// writePackaged copies one file, with the changes upstream's build makes.
func (b *builder) writePackaged(local, dest, rel string, bundled bool) error {
	isJSON := strings.HasSuffix(rel, ".json") || strings.HasSuffix(rel, ".code-snippets")
	if !isJSON {
		if err := copyFile(local, dest); err != nil {
			return err
		}
		if strings.HasSuffix(rel, ".sh") {
			return setExecutable(dest)
		}
		return nil
	}
	data, err := os.ReadFile(local)
	if err != nil {
		return fmt.Errorf("read %s: %w", rel, err)
	}
	if rel == "package.json" && bundled {
		if data, err = bundledManifest(data); err != nil {
			return fmt.Errorf("package.json: %w", err)
		}
	} else {
		data = minify(data)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	return nil
}

// bundledManifest is updateExtensionPackageJSON's change for a bundled
// extension (fromLocal): without scripts and dependencies, main in dist/.
func bundledManifest(data []byte) ([]byte, error) {
	v, err := jsjson.Parse(data)
	if err != nil {
		return nil, err
	}
	m, ok := v.(*jsjson.Object)
	if !ok {
		return nil, errors.New("not an object")
	}
	m.Delete("scripts")
	m.Delete("dependencies")
	m.Delete("devDependencies")
	if main, ok := m.Get("main"); ok {
		if s, ok := main.(string); ok && s != "" {
			m.Set("main", strings.Replace(s, "/out/", "/dist/", 1))
		}
	}
	return jsjson.Stringify(m)
}

// minify is minifyExtensionResources: a file that jsonc-parser reads without
// an error is written back as JSON.stringify gives it; any other is kept.
func minify(data []byte) []byte {
	v, err := jsjson.ParseJSONC(data)
	if err != nil {
		return data
	}
	out, err := jsjson.Stringify(v)
	if err != nil {
		return data
	}
	return out
}

func setExecutable(p string) error {
	st, err := os.Stat(p)
	if err != nil {
		return fmt.Errorf("stat: %w", err)
	}
	if err := os.Chmod(p, st.Mode().Perm()|0o111); err != nil {
		return fmt.Errorf("chmod: %w", err)
	}
	return nil
}

// packSharedTypeScript puts the shared TypeScript at
// extensions/node_modules/typescript, without its test folders and with the
// files isPackagedTypeScriptFile keeps.
func (b *builder) packSharedTypeScript() (int, error) {
	folder := filepath.Join(b.stagedExtensions(), "node_modules", "typescript")
	dest := filepath.Join(b.packaged(), "node_modules", "typescript")
	n := 0
	err := filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != folder && (d.Name() == "test" || d.Name() == "tests") {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(folder, p)
		if err != nil {
			return err
		}
		if !isPackagedTypeScriptFile(filepath.ToSlash(rel)) {
			return nil
		}
		n++
		return copyFile(p, filepath.Join(dest, rel))
	})
	if err != nil {
		return 0, fmt.Errorf("shared typescript: %w", err)
	}
	return n, nil
}

// findPackageFolder finds an installed package as Node resolves it from dir.
func findPackageFolder(dir, name string) (string, error) {
	for current := dir; ; current = filepath.Dir(current) {
		candidate := filepath.Join(current, "node_modules", filepath.FromSlash(name))
		if _, err := os.Stat(filepath.Join(candidate, "package.json")); err == nil {
			return candidate, nil
		}
		if filepath.Dir(current) == current {
			return "", fmt.Errorf("cannot find package %s from %s", name, dir)
		}
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
