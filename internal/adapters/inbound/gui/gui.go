// Package gui is the Gio adapter: it opens the native window, turns window
// events into workbench calls and draws the workbench scene. It is the only
// package that imports gioui.org (the architecture test enforces this).
package gui

import (
	"errors"
	"fmt"
	"image"
	stdcolor "image/color"

	"gioui.org/app"
	"gioui.org/gpu/headless"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vinaycharlie01/gocode/internal/application/workbench"
	"github.com/vinaycharlie01/gocode/internal/domain/layout"
)

// draw adds the scene to ops, scaling CSS pixels by scale device pixels.
func draw(ops *op.Ops, scene workbench.Scene, scale float64) {
	for _, f := range scene.Fills {
		r := image.Rect(px(f.Rect.X, scale), px(f.Rect.Y, scale), px(f.Rect.X+f.Rect.W, scale), px(f.Rect.Y+f.Rect.H, scale))
		cr, cg, cb, ca := f.Color.NRGBA()
		paint.FillShape(ops, stdcolor.NRGBA{R: cr, G: cg, B: cb, A: ca}, clip.Rect(r).Op())
	}
}

// px rounds a CSS pixel edge to a device pixel, as Chromium snaps a layout
// box's edges.
func px(v, scale float64) int {
	return int(v*scale + 0.5)
}

// Run opens the workbench window and serves it until the window closes.
// It must be called from a goroutine other than the one running app.Main.
func Run(wb *workbench.Workbench, title string, size layout.Size) error {
	w := new(app.Window)
	w.Option(
		app.Title(title),
		app.Size(unit.Dp(size.W), unit.Dp(size.H)),
		app.MinSize(unit.Dp(400), unit.Dp(270)), // window.ts WindowMinimumSize.WIDTH, HEIGHT
		app.Decorated(false),                    // the custom title bar, titlebarPart.ts
	)
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			if e.Err != nil {
				return fmt.Errorf("workbench window: %w", e.Err)
			}
			return nil
		case app.FrameEvent:
			ops.Reset()
			scale := float64(e.Metric.PxPerDp)
			window := layout.Size{W: float64(e.Size.X) / scale, H: float64(e.Size.Y) / scale}
			draw(&ops, wb.Scene(window), scale)
			// The custom title bar moves the window, as -webkit-app-region: drag does.
			system.ActionInputOp(system.ActionMove).Add(&ops)
			e.Frame(&ops)
		}
	}
}

// ErrNoGPU means no offscreen GPU context could be made.
var ErrNoGPU = errors.New("no headless GPU context")

// Screenshot draws one frame of the workbench offscreen at the given size and
// device scale, the input of the pixel comparison (ledger look/screenshot-diff).
func Screenshot(wb *workbench.Workbench, size layout.Size, scale float64) (*image.RGBA, error) {
	w, h := px(size.W, scale), px(size.H, scale)
	win, err := headless.NewWindow(w, h)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoGPU, err)
	}
	defer win.Release()
	var ops op.Ops
	draw(&ops, wb.Scene(size), scale)
	if err := win.Frame(&ops); err != nil {
		return nil, fmt.Errorf("draw frame: %w", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := win.Screenshot(img); err != nil {
		return nil, fmt.Errorf("read frame: %w", err)
	}
	return img, nil
}
