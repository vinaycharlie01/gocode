// Package ports declares the capabilities the application core needs from the
// outside world. Adapters in internal/adapters implement them; the core never
// imports an adapter.
package ports

import "context"

// FileReader reads a whole file. Paths are OS paths.
type FileReader interface {
	ReadFile(ctx context.Context, path string) ([]byte, error)
}

// DirEntry is one entry of a directory listing.
type DirEntry struct {
	Name  string
	IsDir bool
}

// DirReader lists a directory. A missing directory is an error that wraps
// fs.ErrNotExist.
type DirReader interface {
	ReadDir(ctx context.Context, path string) ([]DirEntry, error)
}
