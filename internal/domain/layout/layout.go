// Package layout places the workbench parts in a window, in CSS pixels.
//
// Upstream: src/vs/workbench/browser/layout.ts (createGridDescriptor,
// LayoutStateKeys defaults in initLayoutState) with the part sizes of
// activitybarPart.ts ACTIVITYBAR_WIDTH, statusbarPart.ts HEIGHT and
// platform/window/common/window.ts DEFAULT_CUSTOM_TITLEBAR_HEIGHT.
//
// This is the classic grid. 1.151.0 defaults workbench.modernUI to true,
// whose floating cards, gaps and corner radii (contrib/modernUI) are not
// ported yet (ledger workbench/contrib/modernUI).
package layout

import "math"

// Part sizes from upstream.
const (
	TitleBarHeight     = 35 // window.ts DEFAULT_CUSTOM_TITLEBAR_HEIGHT, command center visible
	ActivityBarWidth   = 48 // activitybarPart.ts ActivitybarPart.ACTIVITYBAR_WIDTH
	StatusBarHeight    = 22 // statusbarPart.ts StatusbarPart.HEIGHT
	EditorTabHeight    = 35 // editorTabsControl.ts EDITOR_TAB_HEIGHT.normal
	maxDefaultSideSize = 300
)

// DefaultWorkspaceWindow is window.ts DEFAULT_WORKSPACE_WINDOW_SIZE.
var DefaultWorkspaceWindow = Size{W: 1440, H: 900}

// DefaultEmptyWindow is window.ts DEFAULT_EMPTY_WINDOW_SIZE.
var DefaultEmptyWindow = Size{W: 1200, H: 800}

// Size is a width and height in CSS pixels.
type Size struct{ W, H float64 }

// Rect is a part's bounds in CSS pixels; a hidden part is the zero Rect.
type Rect struct{ X, Y, W, H float64 }

// Empty reports whether the rect has no area.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// State is the part of layout.ts LayoutStateModel that places the parts.
type State struct {
	SideBarHidden      bool
	SideBarSize        float64
	PanelHidden        bool
	PanelSize          float64
	AuxiliaryBarHidden bool
	AuxiliaryBarSize   float64
	StatusBarHidden    bool
	ActivityBarHidden  bool
}

// DefaultState is initLayoutState's defaults for a window of the given size:
// SIDEBAR_SIZE min(300, width/4), PANEL_SIZE height/3 for a bottom panel,
// AUXILIARYBAR_SIZE min(300, width/4); the side bar is hidden in an empty
// window, the panel hidden by default (PANEL_HIDDEN).
func DefaultState(window Size, emptyWorkspace bool) State {
	side := math.Min(maxDefaultSideSize, window.W/4)
	return State{
		SideBarHidden:      emptyWorkspace,
		SideBarSize:        side,
		PanelHidden:        true,
		PanelSize:          window.H / 3,
		AuxiliaryBarHidden: true,
		AuxiliaryBarSize:   side,
	}
}

// Parts are the bounds of each workbench part.
type Parts struct {
	TitleBar, ActivityBar, SideBar, Editor, Panel, AuxiliaryBar, StatusBar Rect
}

// Place lays the parts out as the default grid of createGridDescriptor: the
// title bar on top, the status bar at the bottom, between them from left to
// right the activity bar, the side bar, the editor over the panel, and the
// auxiliary bar; the side bar on the left and the panel at the bottom.
func Place(window Size, s State) Parts {
	var p Parts
	p.TitleBar = Rect{0, 0, window.W, TitleBarHeight}
	statusH := 0.0
	if !s.StatusBarHidden {
		statusH = StatusBarHeight
		p.StatusBar = Rect{0, window.H - statusH, window.W, statusH}
	}
	top := float64(TitleBarHeight)
	middleH := math.Max(0, window.H-top-statusH)
	x := 0.0
	if !s.ActivityBarHidden {
		p.ActivityBar = Rect{0, top, ActivityBarWidth, middleH}
		x = ActivityBarWidth
	}
	right := window.W
	if !s.AuxiliaryBarHidden {
		w := math.Min(s.AuxiliaryBarSize, math.Max(0, right-x))
		p.AuxiliaryBar = Rect{right - w, top, w, middleH}
		right -= w
	}
	if !s.SideBarHidden {
		w := math.Min(s.SideBarSize, math.Max(0, right-x))
		p.SideBar = Rect{x, top, w, middleH}
		x += w
	}
	editorH := middleH
	if !s.PanelHidden {
		h := math.Min(s.PanelSize, middleH)
		p.Panel = Rect{x, top + middleH - h, math.Max(0, right-x), h}
		editorH -= h
	}
	p.Editor = Rect{x, top, math.Max(0, right-x), editorH}
	return p
}
