// Package theme loads color themes contributed by extensions.
//
// Upstream: src/vs/workbench/services/themes/common/colorThemeData.ts
// (_loadColorTheme) and themeExtensionPoints.ts (contributes.themes).
package theme

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/vinaycharlie01/gocode/internal/base/color"
	"github.com/vinaycharlie01/gocode/internal/base/jsonc"
	domain "github.com/vinaycharlie01/gocode/internal/domain/theme"
	"github.com/vinaycharlie01/gocode/internal/ports"
)

// defaultColorConfigValue is colorThemeData.ts DEFAULT_COLOR_CONFIG_VALUE: a
// color set to it is removed so the registry default applies.
const defaultColorConfigValue = "default"

// red is Color.red, what Color.fromHex returns for a value it cannot parse.
var red = color.RGBA{R: 255, A: 1}

// ErrThemeNotFound is returned when no contribution has the requested id.
var ErrThemeNotFound = errors.New("color theme not found")

type themeFile struct {
	Include              string                     `json:"include"`
	Colors               map[string]json.RawMessage `json:"colors"`
	TokenColors          json.RawMessage            `json:"tokenColors"`
	Settings             json.RawMessage            `json:"settings"`
	SemanticHighlighting bool                       `json:"semanticHighlighting"`
}

// LoadColorTheme reads the theme file at location and the files it includes,
// the included file first, so the including file's colors win.
func LoadColorTheme(ctx context.Context, files ports.FileReader, location string) (*domain.ColorTheme, error) {
	result := &domain.ColorTheme{Colors: map[string]color.RGBA{}}
	if err := load(ctx, files, location, result, 0); err != nil {
		return nil, err
	}
	return result, nil
}

// maxIncludeDepth stops an include cycle; upstream has none and would recurse
// until the stack overflows.
const maxIncludeDepth = 32

func load(ctx context.Context, files ports.FileReader, location string, result *domain.ColorTheme, depth int) error {
	if depth > maxIncludeDepth {
		return fmt.Errorf("load color theme %s: include chain deeper than %d", location, maxIncludeDepth)
	}
	if !strings.EqualFold(filepath.Ext(location), ".json") {
		// .tmTheme files are converted by convertSettings upstream (ledger workbench/services/themes).
		return fmt.Errorf("load color theme %s: only .json themes are supported", location)
	}
	content, err := files.ReadFile(ctx, location)
	if err != nil {
		return fmt.Errorf("load color theme: %w", err)
	}
	var file themeFile
	if err := jsonc.Unmarshal(content, &file); err != nil {
		return fmt.Errorf("problems parsing JSON theme file %s: %w", location, err)
	}
	if file.Include != "" {
		if err := load(ctx, files, filepath.Join(filepath.Dir(location), file.Include), result, depth+1); err != nil {
			return err
		}
	}
	if len(file.Settings) > 0 && file.Settings[0] == '[' {
		var rules []json.RawMessage
		if err := json.Unmarshal(file.Settings, &rules); err != nil {
			return fmt.Errorf("parse settings of %s: %w", location, err)
		}
		result.TokenColors = append(result.TokenColors, rules...)
		return nil
	}
	result.SemanticHighlighting = result.SemanticHighlighting || file.SemanticHighlighting
	for id, raw := range file.Colors {
		var value string
		if json.Unmarshal(raw, &value) != nil {
			continue // upstream ignores a value that is not a string
		}
		if value == defaultColorConfigValue {
			delete(result.Colors, id)
			continue
		}
		parsed, ok := color.ParseHex(value)
		if !ok {
			parsed = red
		}
		result.Colors[id] = parsed
	}
	if len(file.TokenColors) > 0 {
		switch file.TokenColors[0] {
		case '[':
			var rules []json.RawMessage
			if err := json.Unmarshal(file.TokenColors, &rules); err != nil {
				return fmt.Errorf("parse tokenColors of %s: %w", location, err)
			}
			result.TokenColors = append(result.TokenColors, rules...)
		case '"':
			return fmt.Errorf("load color theme %s: tokenColors as a .tmTheme path is not supported yet", location)
		default:
			return fmt.Errorf("problem parsing color theme file %s: property 'tokenColors' should be either an array or a path", location)
		}
	}
	return nil
}

// Contribution is one entry of an extension's contributes.themes.
type Contribution struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	UITheme string `json:"uiTheme"`
	Path    string `json:"path"`
}

type manifest struct {
	Contributes struct {
		Themes []Contribution `json:"themes"`
	} `json:"contributes"`
}

// Contributions reads contributes.themes of the extension in dir, with
// %key% labels replaced from package.nls.json as the extension scanner does.
func Contributions(ctx context.Context, files ports.FileReader, dir string) ([]Contribution, error) {
	content, err := files.ReadFile(ctx, filepath.Join(dir, "package.json"))
	if err != nil {
		return nil, fmt.Errorf("read theme contributions: %w", err)
	}
	var m manifest
	if err := jsonc.Unmarshal(content, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", dir, err)
	}
	nls := map[string]any{}
	if content, err := files.ReadFile(ctx, filepath.Join(dir, "package.nls.json")); err == nil {
		if err := jsonc.Unmarshal(content, &nls); err != nil {
			return nil, fmt.Errorf("parse package.nls.json of %s: %w", dir, err)
		}
	}
	out := m.Contributes.Themes
	for i := range out {
		if key, ok := strings.CutPrefix(out[i].Label, "%"); ok && strings.HasSuffix(key, "%") {
			if s, ok := nls[strings.TrimSuffix(key, "%")].(string); ok {
				out[i].Label = s
			}
		}
		out[i].Path = filepath.Join(dir, out[i].Path)
	}
	return out, nil
}

// LoadContributed finds the contribution with the theme id (the settings
// value of workbench.colorTheme) in the extension dirs and loads it.
func LoadContributed(ctx context.Context, files ports.FileReader, extensionDirs []string, id string) (*domain.ColorTheme, error) {
	for _, dir := range extensionDirs {
		contributions, err := Contributions(ctx, files, dir)
		if err != nil {
			continue // an extension without a readable manifest contributes nothing
		}
		for _, c := range contributions {
			if c.ID != id && c.Label != id {
				continue
			}
			t, err := LoadColorTheme(ctx, files, c.Path)
			if err != nil {
				return nil, err
			}
			t.ID, t.Label, t.Kind = c.ID, c.Label, domain.Kind(c.UITheme)
			return t, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrThemeNotFound, id)
}
