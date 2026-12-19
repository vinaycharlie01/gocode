package ledger

import "testing"

func TestParse(t *testing.T) {
	t.Parallel()
	r, err := Parse("| seam/rpc | extension host seam | M1 | ported | [3 M] x | go test -run 'A|B' |")
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "seam/rpc" || r.Status != "ported" || r.Evidence != "go test -run 'A|B'" {
		t.Fatalf("Parse = %+v", r)
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()
	area := "extension host seam"
	tests := []struct {
		name string
		row  Row
		bad  bool
	}{
		{name: "todo", row: Row{ID: "a", Area: area, Status: "todo"}},
		{name: "ported without gap", row: Row{ID: "a", Area: area, Status: "ported"}, bad: true},
		{name: "verified without evidence", row: Row{ID: "a", Area: area, Status: "verified"}, bad: true},
		{name: "verified with class 3 gap", row: Row{ID: "a", Area: area, Status: "verified", Gaps: "[3 S] x", Evidence: "t"}, bad: true},
		{name: "unknown status", row: Row{ID: "a", Area: area, Status: "done"}, bad: true},
		{name: "unknown area", row: Row{ID: "a", Area: "nowhere", Status: "todo"}, bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := len(Check([]Row{tt.row})) > 0; got != tt.bad {
				t.Fatalf("Check(%+v) problems = %v, want %v", tt.row, got, tt.bad)
			}
		})
	}
	if len(Check([]Row{{ID: "a", Area: area, Status: "todo"}, {ID: "a", Area: area, Status: "todo"}})) == 0 {
		t.Fatal("duplicate rows passed")
	}
}
