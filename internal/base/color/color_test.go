package color

import "testing"

// The cases of src/vs/base/test/common/color.test.ts "parseHex", in its order.
func TestParseHex(t *testing.T) {
	t.Parallel()
	invalid := []string{"", "#", "#0102030"}
	for _, in := range invalid {
		if _, ok := ParseHex(in); ok {
			t.Errorf("ParseHex(%q) succeeded, want null", in)
		}
	}
	valid := []struct {
		in   string
		want RGBA
	}{
		{"#FFFFG0", RGBA{255, 255, 0, 1}},
		{"#FFFFg0", RGBA{255, 255, 0, 1}},
		{"#-FFF00", RGBA{15, 255, 0, 1}},
		{"#000000", RGBA{0, 0, 0, 1}},
		{"#FFFFFF", RGBA{255, 255, 255, 1}},
		{"#FF0000", RGBA{255, 0, 0, 1}},
		{"#00FF00", RGBA{0, 255, 0, 1}},
		{"#0000FF", RGBA{0, 0, 255, 1}},
		{"#FFFF00", RGBA{255, 255, 0, 1}},
		{"#00FFFF", RGBA{0, 255, 255, 1}},
		{"#FF00FF", RGBA{255, 0, 255, 1}},
		{"#C0C0C0", RGBA{192, 192, 192, 1}},
		{"#808080", RGBA{128, 128, 128, 1}},
		{"#800000", RGBA{128, 0, 0, 1}},
		{"#808000", RGBA{128, 128, 0, 1}},
		{"#008000", RGBA{0, 128, 0, 1}},
		{"#800080", RGBA{128, 0, 128, 1}},
		{"#008080", RGBA{0, 128, 128, 1}},
		{"#000080", RGBA{0, 0, 128, 1}},
		{"#010203", RGBA{1, 2, 3, 1}},
		{"#040506", RGBA{4, 5, 6, 1}},
		{"#070809", RGBA{7, 8, 9, 1}},
		{"#0a0A0a", RGBA{10, 10, 10, 1}},
		{"#0b0B0b", RGBA{11, 11, 11, 1}},
		{"#0c0C0c", RGBA{12, 12, 12, 1}},
		{"#0d0D0d", RGBA{13, 13, 13, 1}},
		{"#0e0E0e", RGBA{14, 14, 14, 1}},
		{"#0f0F0f", RGBA{15, 15, 15, 1}},
		{"#a0A0a0", RGBA{160, 160, 160, 1}},
		{"#CFA", RGBA{204, 255, 170, 1}},
		{"#CFA8", RGBA{204, 255, 170, 0.533}},
	}
	for _, tt := range valid {
		got, ok := ParseHex(tt.in)
		if !ok || got != tt.want {
			t.Errorf("ParseHex(%q) = %v, %v; want %v", tt.in, got, ok, tt.want)
		}
	}
}
