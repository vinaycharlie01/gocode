// Command gocode is the GoCode desktop app: VS Code 1.151.0 rebuilt in Go.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"log/slog"
	"os"

	"gioui.org/app"

	"github.com/vinaycharlie01/gocode/internal/adapters/inbound/gui"
	"github.com/vinaycharlie01/gocode/internal/application/workbench"
	"github.com/vinaycharlie01/gocode/internal/bootstrap"
	"github.com/vinaycharlie01/gocode/internal/domain/layout"
)

func main() {
	themeID := flag.String("theme", bootstrap.DefaultColorTheme, "color theme id (workbench.colorTheme)")
	width := flag.Float64("width", layout.DefaultWorkspaceWindow.W, "window width in CSS pixels")
	height := flag.Float64("height", layout.DefaultWorkspaceWindow.H, "window height in CSS pixels")
	empty := flag.Bool("empty", false, "open an empty window (no folder)")
	screenshot := flag.String("screenshot", "", "draw one frame offscreen to this PNG and exit")
	scale := flag.Float64("scale", 1, "device pixels per CSS pixel for -screenshot")
	flag.Parse()

	size := layout.Size{W: *width, H: *height}
	wb, err := bootstrap.Workbench(context.Background(), bootstrap.Options{ColorTheme: *themeID, Window: size, EmptyWorkspace: *empty})
	if err != nil {
		slog.Error("start workbench", "error", err)
		os.Exit(1)
	}
	if *screenshot != "" {
		if err := writeScreenshot(wb, size, *scale, *screenshot); err != nil {
			slog.Error("screenshot", "error", err)
			os.Exit(1)
		}
		return
	}
	go func() {
		if err := gui.Run(wb, "GoCode", size); err != nil {
			slog.Error("window", "error", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

func writeScreenshot(wb *workbench.Workbench, size layout.Size, scale float64, path string) error {
	img, err := gui.Screenshot(wb, size, scale)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create screenshot: %w", err)
	}
	if err := png.Encode(f, img); err != nil {
		return errors.Join(fmt.Errorf("encode screenshot: %w", err), f.Close())
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close screenshot: %w", err)
	}
	return nil
}
