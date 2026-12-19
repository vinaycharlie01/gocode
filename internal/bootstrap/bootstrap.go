// Package bootstrap is the composition root: it builds the adapters and the
// application services and wires them together. Only cmd/gocode calls it.
package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/vinaycharlie01/gocode/internal/adapters/outbound/disk"
	apptheme "github.com/vinaycharlie01/gocode/internal/application/theme"
	"github.com/vinaycharlie01/gocode/internal/application/workbench"
	"github.com/vinaycharlie01/gocode/internal/domain/layout"
	"github.com/vinaycharlie01/gocode/internal/upstream"
)

// DefaultColorTheme is workbenchThemeService.ts
// ThemeSettingDefaults.COLOR_THEME_DARK at 1.151.0.
const DefaultColorTheme = "Dark 2026"

// Options are the startup choices of one window.
type Options struct {
	ColorTheme     string
	Window         layout.Size
	EmptyWorkspace bool
}

// Workbench builds the workbench of one window. Built-in extensions are read
// from the upstream checkout until the port packages its own copy.
func Workbench(ctx context.Context, opts Options) (*workbench.Workbench, error) {
	src, err := upstream.Source()
	if err != nil {
		return nil, err
	}
	files := disk.Disk{}
	th, err := apptheme.LoadContributed(ctx, files, []string{filepath.Join(src, "extensions", "theme-defaults")}, opts.ColorTheme)
	if err != nil {
		return nil, fmt.Errorf("load color theme: %w", err)
	}
	return workbench.New(th, opts.Window, opts.EmptyWorkspace), nil
}
