// Package disk is the local disk adapter for internal/ports.
package disk

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/vinaycharlie01/gocode/internal/ports"
)

// Disk reads and writes the local file system.
type Disk struct{}

// ReadFile reads path unless ctx is already done.
func (Disk) ReadFile(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	return data, nil
}

// ReadDir lists path unless ctx is already done. A symbolic link counts as
// a directory when it points to one, as fileService.resolve follows links.
func (Disk) ReadDir(ctx context.Context, path string) ([]ports.DirEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("read dir %s: %w", path, err)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("read dir: %w", err)
	}
	out := make([]ports.DirEntry, 0, len(entries))
	for _, e := range entries {
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(filepath.Join(path, e.Name())); err == nil {
				isDir = st.IsDir()
			}
		}
		out = append(out, ports.DirEntry{Name: e.Name(), IsDir: isDir})
	}
	return out, nil
}
