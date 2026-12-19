package gui

import (
	"errors"
	"image/color"
	"testing"

	"github.com/vinaycharlie01/gocode/internal/application/workbench"
	basecolor "github.com/vinaycharlie01/gocode/internal/base/color"
	"github.com/vinaycharlie01/gocode/internal/domain/layout"
	"github.com/vinaycharlie01/gocode/internal/domain/theme"
)

// The offscreen frame has each part's color at a point inside it and the
// 1px side bar border at x = 347, at device scale 1 and 2.
func TestScreenshot(t *testing.T) {
	c := func(v uint8) basecolor.RGBA { return basecolor.RGBA{R: v, G: v, B: v, A: 1} }
	th := &theme.ColorTheme{Colors: map[string]basecolor.RGBA{
		"titleBar.activeBackground": c(10), "activityBar.background": c(20), "sideBar.background": c(30),
		"sideBar.border": c(40), "editor.background": c(50), "statusBar.background": c(60),
	}}
	wb := workbench.New(th, layout.DefaultWorkspaceWindow, false)
	for _, scale := range []float64{1, 2} {
		img, err := Screenshot(wb, layout.DefaultWorkspaceWindow, scale)
		if errors.Is(err, ErrNoGPU) {
			t.Skipf("%v (run under a display, e.g. Xvfb)", err)
		}
		if err != nil {
			t.Fatal(err)
		}
		at := func(x, y float64) color.RGBA { return img.RGBAAt(int(x*scale), int(y*scale)) }
		for _, p := range []struct {
			x, y float64
			want uint8
		}{{700, 10, 10}, {20, 400, 20}, {200, 400, 30}, {347, 400, 40}, {346, 400, 30}, {348, 400, 50}, {700, 890, 60}} {
			if got := at(p.x, p.y); got != (color.RGBA{p.want, p.want, p.want, 255}) {
				t.Errorf("scale %v: pixel (%v, %v) = %v, want gray %d", scale, p.x, p.y, got, p.want)
			}
		}
	}
}
