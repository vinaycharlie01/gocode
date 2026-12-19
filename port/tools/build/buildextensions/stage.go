package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// sharedBuildFiles are the files of upstream/extensions that every
// esbuild.mts imports, with the one file of build/ they import.
var sharedBuildFiles = []string{
	"extensions/esbuild-common.mts",
	"extensions/esbuild-extension-common.mts",
	"extensions/esbuild-webview-common.mts",
	"extensions/tsconfig.base.json",
	"build/lib/buildEvents.ts",
}

// skippedFolders are left out of the staged copy: installed packages of a
// developer checkout and earlier build output.
var skippedFolders = map[string]bool{"node_modules": true, "dist": true, "out": true, ".vscode-test": true}

// stage copies the shipped extensions and the shared build scripts to
// out/build, keeping upstream's layout so the scripts' relative imports hold.
func (b *builder) stage(ctx context.Context) error {
	for _, f := range sharedBuildFiles {
		if err := copyFile(filepath.Join(b.src, f), filepath.Join(b.out, "build", f)); err != nil {
			return err
		}
	}
	names, err := shipped(b.src)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("stage: %w", err)
		}
		staged := filepath.Join(b.stagedExtensions(), name)
		if err := copyTree(filepath.Join(b.src, "extensions", name), staged); err != nil {
			return err
		}
		_, err := os.Stat(filepath.Join(staged, "esbuild.mts"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("stat esbuild.mts: %w", err)
		}
		b.extensions = append(b.extensions, extension{name: name, src: staged, bundled: err == nil})
	}
	return nil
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
		if d.IsDir() {
			if path != from && skippedFolders[d.Name()] {
				return fs.SkipDir
			}
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil // upstream's extensions hold no links; a socket or device is not packaged
		}
		return copyFile(path, filepath.Join(to, rel))
	})
	if err != nil {
		return fmt.Errorf("copy %s: %w", from, err)
	}
	return nil
}

// copyFile copies a regular file and its permission bits.
func copyFile(from, to string) (err error) {
	in, err := os.Open(from)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return fmt.Errorf("stat: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	outFile, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, st.Mode().Perm())
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}
	defer func() {
		if cerr := outFile.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close %s: %w", to, cerr)
		}
	}()
	if _, err := io.Copy(outFile, in); err != nil {
		return fmt.Errorf("copy %s: %w", from, err)
	}
	return nil
}
