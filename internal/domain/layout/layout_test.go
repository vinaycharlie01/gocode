package layout

import "testing"

func TestDefaultState(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		window        Size
		empty         bool
		side          float64
		panel         float64
		sideBarHidden bool
	}{
		{name: "workspace window", window: DefaultWorkspaceWindow, side: 300, panel: 300},
		{name: "narrow window", window: Size{W: 800, H: 600}, side: 200, panel: 200},
		{name: "empty window", window: DefaultEmptyWindow, empty: true, side: 300, panel: 800.0 / 3, sideBarHidden: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := DefaultState(tt.window, tt.empty)
			if s.SideBarSize != tt.side || s.PanelSize != tt.panel || s.SideBarHidden != tt.sideBarHidden || !s.PanelHidden {
				t.Fatalf("DefaultState = %+v", s)
			}
		})
	}
}

func TestPlace(t *testing.T) {
	t.Parallel()
	s := DefaultState(DefaultWorkspaceWindow, false)
	s.PanelHidden = false
	p := Place(DefaultWorkspaceWindow, s)
	want := Parts{
		TitleBar:    Rect{0, 0, 1440, 35},
		ActivityBar: Rect{0, 35, 48, 843},
		SideBar:     Rect{48, 35, 300, 843},
		Editor:      Rect{348, 35, 1092, 543},
		Panel:       Rect{348, 578, 1092, 300},
		StatusBar:   Rect{0, 878, 1440, 22},
	}
	if p != want {
		t.Fatalf("Place =\n%+v\nwant\n%+v", p, want)
	}
}

func TestPlace_tinyWindowHasNoNegativeSizes(t *testing.T) {
	t.Parallel()
	s := DefaultState(Size{W: 1440, H: 900}, false)
	s.PanelHidden, s.AuxiliaryBarHidden = false, false
	p := Place(Size{W: 100, H: 40}, s)
	for name, r := range map[string]Rect{"side": p.SideBar, "editor": p.Editor, "panel": p.Panel, "aux": p.AuxiliaryBar, "activity": p.ActivityBar} {
		if r.W < 0 || r.H < 0 {
			t.Errorf("%s = %+v", name, r)
		}
	}
}
