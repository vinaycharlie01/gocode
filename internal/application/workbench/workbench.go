// Package workbench turns the window's layout and theme into a scene the GUI
// adapter draws. It knows nothing of the GUI toolkit.
//
// Upstream: the updateStyles methods of the parts under
// src/vs/workbench/browser/parts (titlebarPart.ts, activitybarPart.ts,
// sidebarPart.ts, editorPart.ts, panelPart.ts, statusbarPart.ts), which set
// each part's background and border from its theme colors.
package workbench

import (
	"github.com/vinaycharlie01/gocode/internal/base/color"
	"github.com/vinaycharlie01/gocode/internal/domain/layout"
	"github.com/vinaycharlie01/gocode/internal/domain/theme"
)

// Fill is one solid rectangle of the scene, in CSS pixels.
type Fill struct {
	Rect    layout.Rect
	Color   color.RGBA
	ColorID string
}

// Scene is what one frame draws, back to front.
type Scene struct {
	Fills []Fill
	// MissingColors are color ids the theme does not define; upstream falls
	// back to the color registry, which is not ported yet.
	MissingColors []string
}

// Workbench is the window's workbench state.
type Workbench struct {
	Theme          *theme.ColorTheme
	State          layout.State
	EmptyWorkspace bool
}

// New returns the workbench of a window of the given size with the
// default layout state.
func New(t *theme.ColorTheme, window layout.Size, emptyWorkspace bool) *Workbench {
	return &Workbench{Theme: t, State: layout.DefaultState(window, emptyWorkspace), EmptyWorkspace: emptyWorkspace}
}

// borderWidth is the 1px border the parts draw from their border colors.
const borderWidth = 1

// Scene returns the frame for a window of the given size.
func (w *Workbench) Scene(window layout.Size) Scene {
	p := layout.Place(window, w.State)
	var s Scene
	fill := func(r layout.Rect, id string) {
		if r.Empty() {
			return
		}
		c, ok := w.Theme.Color(id)
		if !ok {
			s.MissingColors = append(s.MissingColors, id)
			return
		}
		s.Fills = append(s.Fills, Fill{Rect: r, Color: c, ColorID: id})
	}
	statusBackground := "statusBar.background"
	if w.EmptyWorkspace {
		statusBackground = "statusBar.noFolderBackground"
	}
	fill(p.TitleBar, "titleBar.activeBackground")
	fill(p.ActivityBar, "activityBar.background")
	fill(p.SideBar, "sideBar.background")
	fill(p.Editor, "editor.background")
	fill(p.Panel, "panel.background")
	fill(p.AuxiliaryBar, "sideBar.background")
	fill(p.StatusBar, statusBackground)
	// Borders draw inside their part, as the parts' CSS borders do.
	if !p.TitleBar.Empty() {
		fill(layout.Rect{X: p.TitleBar.X, Y: p.TitleBar.Y + p.TitleBar.H - borderWidth, W: p.TitleBar.W, H: borderWidth}, "titleBar.border")
	}
	if !p.ActivityBar.Empty() {
		fill(layout.Rect{X: p.ActivityBar.X + p.ActivityBar.W - borderWidth, Y: p.ActivityBar.Y, W: borderWidth, H: p.ActivityBar.H}, "activityBar.border")
	}
	if !p.SideBar.Empty() {
		fill(layout.Rect{X: p.SideBar.X + p.SideBar.W - borderWidth, Y: p.SideBar.Y, W: borderWidth, H: p.SideBar.H}, "sideBar.border")
	}
	if !p.Panel.Empty() {
		fill(layout.Rect{X: p.Panel.X, Y: p.Panel.Y, W: p.Panel.W, H: borderWidth}, "panel.border")
	}
	if !p.StatusBar.Empty() {
		fill(layout.Rect{X: p.StatusBar.X, Y: p.StatusBar.Y, W: p.StatusBar.W, H: borderWidth}, "statusBar.border")
	}
	return s
}
