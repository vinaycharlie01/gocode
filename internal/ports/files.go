// Package ports declares the capabilities the application core needs from the
// outside world. Adapters in internal/adapters implement them; the core never
// imports an adapter.
package ports

import "context"

// FileReader reads a whole file. Paths are OS paths.
type FileReader interface {
	ReadFile(ctx context.Context, path string) ([]byte, error)
}
