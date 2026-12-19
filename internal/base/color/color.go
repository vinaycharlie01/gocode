// Package color ports the parts of src/vs/base/common/color.ts that the
// workbench needs to read theme colors: RGBA and Color.Format.CSS.parseHex.
package color

import "math"

// RGBA is a color with 8-bit channels and an alpha in [0, 1], as upstream's RGBA.
type RGBA struct {
	R, G, B uint8
	A       float64
}

// ParseHex ports Color.Format.CSS.parseHex: #RGB, #RGBA, #RRGGBB and
// #RRGGBBAA. A non-hex digit reads as 0, as upstream's _parseHexDigit does.
// It reports false for any other length or a missing '#'.
func ParseHex(hex string) (RGBA, bool) {
	if len(hex) == 0 || hex[0] != '#' {
		return RGBA{}, false
	}
	pair := func(i int) uint8 { return 16*digit(hex[i]) + digit(hex[i+1]) }
	alpha := func(a uint8) float64 { return roundFloat(float64(a)/255, 3) }
	single := func(i int) uint8 { return 17 * digit(hex[i]) }
	switch len(hex) {
	case 7:
		return RGBA{pair(1), pair(3), pair(5), 1}, true
	case 9:
		return RGBA{pair(1), pair(3), pair(5), alpha(pair(7))}, true
	case 4:
		return RGBA{single(1), single(2), single(3), 1}, true
	case 5:
		return RGBA{single(1), single(2), single(3), alpha(single(4))}, true
	}
	return RGBA{}, false
}

func digit(c byte) uint8 {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	}
	return 0
}

// NRGBA returns the non-premultiplied 8-bit channels, alpha rounded as the
// browser rounds a CSS alpha to a byte.
func (c RGBA) NRGBA() (r, g, b, a uint8) {
	return c.R, c.G, c.B, uint8(c.A*255 + 0.5)
}

// roundFloat ports color.ts roundFloat, which the RGBA constructor applies to alpha.
func roundFloat(number float64, decimalPoints int) float64 {
	decimal := math.Pow(10, float64(decimalPoints))
	return math.Round(number*decimal) / decimal
}
