// Package disk is the local disk adapter for internal/ports.
package disk

import (
	"context"
	"fmt"
	"os"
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
