// Package upstream locates the VS Code checkout the port follows: the
// microsoft/vscode 1.151.0 tag, read and never edited. VSCODE_SRC names it;
// the default is the upstream/ directory at the repository root.
package upstream

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Version is the upstream tag the port follows.
const Version = "1.151.0"

// ErrNoSource means no upstream checkout was found.
var ErrNoSource = errors.New("no upstream VS Code checkout (set VSCODE_SRC or link upstream/)")

// Source returns the root of the upstream checkout.
func Source() (string, error) {
	dir := os.Getenv("VSCODE_SRC")
	if dir == "" {
		_, file, _, ok := runtime.Caller(0)
		if !ok {
			return "", ErrNoSource
		}
		dir = filepath.Join(filepath.Dir(file), "..", "..", "upstream")
	}
	if _, err := os.Stat(filepath.Join(dir, "src", "vs")); err != nil {
		return "", fmt.Errorf("%w: %s", ErrNoSource, dir)
	}
	return filepath.Clean(dir), nil
}

// TB is the part of testing.TB that RequireSource uses.
type TB interface {
	Helper()
	Skipf(format string, args ...any)
}

// RequireSource returns the upstream checkout or skips the test.
func RequireSource(t TB) string {
	t.Helper()
	dir, err := Source()
	if err != nil {
		t.Skipf("%v", err)
	}
	return dir
}
