package workbench

import (
	"testing"

	"github.com/vinaycharlie01/gocode/internal/base/color"
	"github.com/vinaycharlie01/gocode/internal/domain/layout"
	"github.com/vinaycharlie01/gocode/internal/domain/theme"
)

func TestWorkbench_Scene(t *testing.T) {
	t.Parallel()
	c := func(v uint8) color.RGBA { return color.RGBA{R: v, G: v, B: v, A: 1} }
	th := &theme.ColorTheme{Colors: map[string]color.RGBA{
		"titleBar.activeBackground": c(1), "titleBar.border": c(2),
		"activityBar.background": c(3), "activityBar.border": c(4),
		"sideBar.background": c(5), "sideBar.border": c(6),
		"editor.background": c(7), "statusBar.background": c(8),
		"statusBar.noFolderBackground": c(9),
	}}
	w := New(th, layout.DefaultWorkspaceWindow, false)
	s := w.Scene(layout.DefaultWorkspaceWindow)
	if len(s.MissingColors) != 1 || s.MissingColors[0] != "statusBar.border" {
		t.Fatalf("missing = %v, want only statusBar.border", s.MissingColors)
	}
	byID := map[string]Fill{}
	for _, f := range s.Fills {
		byID[f.ColorID] = f
	}
	if got := byID["sideBar.border"].Rect; got != (layout.Rect{X: 347, Y: 35, W: 1, H: 843}) {
		t.Errorf("side bar border = %+v", got)
	}
	if _, ok := byID["statusBar.noFolderBackground"]; ok {
		t.Error("a folder window drew the no-folder status bar")
	}

	empty := New(th, layout.DefaultEmptyWindow, true).Scene(layout.DefaultEmptyWindow)
	for _, f := range empty.Fills {
		if f.ColorID == "sideBar.background" {
			t.Error("an empty window drew the side bar")
		}
	}
}
