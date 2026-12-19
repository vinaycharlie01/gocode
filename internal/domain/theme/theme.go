// Package theme holds a loaded color theme, the data of
// src/vs/workbench/services/themes/common/colorThemeData.ts ColorThemeData.
package theme

import (
	"encoding/json"

	"github.com/vinaycharlie01/gocode/internal/base/color"
)

// Kind is the theme's base, upstream's ColorScheme as named by a theme
// contribution's uiTheme ("vs", "vs-dark", "hc-black", "hc-light").
type Kind string

// The uiTheme values of contributes.themes.
const (
	KindLight             Kind = "vs"
	KindDark              Kind = "vs-dark"
	KindHighContrastDark  Kind = "hc-black"
	KindHighContrastLight Kind = "hc-light"
)

// ColorTheme is one color theme after its include chain is resolved.
type ColorTheme struct {
	ID     string
	Label  string
	Kind   Kind
	Colors map[string]color.RGBA
	// TokenColors are the TextMate rules in load order, kept raw until the
	// tokenizer ports ITextMateThemingRule.
	TokenColors          []json.RawMessage
	SemanticHighlighting bool
}

// Color returns the theme's own value for a color id. It does not fall back
// to the color registry's defaults, which are not ported yet (ledger
// platform/theme).
func (t *ColorTheme) Color(id string) (color.RGBA, bool) {
	c, ok := t.Colors[id]
	return c, ok
}
