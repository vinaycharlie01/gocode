package theme

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/vinaycharlie01/gocode/internal/base/color"
	"github.com/vinaycharlie01/gocode/internal/upstream"
)

type mapFiles fstest.MapFS

func (m mapFiles) ReadFile(_ context.Context, path string) ([]byte, error) {
	f, ok := m[filepath.ToSlash(path)]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return f.Data, nil
}

func TestLoadColorTheme(t *testing.T) {
	t.Parallel()
	files := mapFiles{
		"t/base.json":  {Data: []byte(`{ "colors": { "a": "#111111", "b": "#222222", "c": "#333333" }, "tokenColors": [ {"scope": "x"} ] }`)},
		"t/child.json": {Data: []byte("{ // comment\n \"include\": \"./base.json\", \"colors\": { \"a\": \"#aaaaaa\", \"b\": \"default\", \"d\": \"nope\", \"e\": 3, }, \"tokenColors\": [ {\"scope\": \"y\"} ] }")},
	}
	got, err := LoadColorTheme(context.Background(), files, "t/child.json")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]color.RGBA{
		"a": {R: 0xaa, G: 0xaa, B: 0xaa, A: 1}, // the including file wins
		"c": {R: 0x33, G: 0x33, B: 0x33, A: 1}, // inherited
		"d": red,                               // Color.fromHex falls back to red
	}
	if len(got.Colors) != len(want) {
		t.Fatalf("colors = %v, want %v", got.Colors, want)
	}
	for id, c := range want {
		if got.Colors[id] != c {
			t.Errorf("color %s = %v, want %v", id, got.Colors[id], c)
		}
	}
	if len(got.TokenColors) != 2 || string(got.TokenColors[0]) != `{"scope": "x"}` {
		t.Errorf("token colors = %s, want the included rules first", got.TokenColors)
	}
}

func TestLoadColorTheme_includeCycle(t *testing.T) {
	t.Parallel()
	files := mapFiles{"t/a.json": {Data: []byte(`{ "include": "./a.json" }`)}}
	if _, err := LoadColorTheme(context.Background(), files, "t/a.json"); err == nil {
		t.Fatal("an include cycle loaded")
	}
}

func TestLoadContributed_notFound(t *testing.T) {
	t.Parallel()
	files := mapFiles{"ext/package.json": {Data: []byte(`{ "contributes": { "themes": [] } }`)}}
	_, err := LoadContributed(context.Background(), files, []string{"ext"}, "Nope")
	if !errors.Is(err, ErrThemeNotFound) {
		t.Fatalf("err = %v, want ErrThemeNotFound", err)
	}
}

type diskFiles struct{}

func (diskFiles) ReadFile(_ context.Context, path string) ([]byte, error) { return os.ReadFile(path) }

// The 1.151.0 default dark theme (workbenchThemeService.ts
// ThemeSettingDefaults.COLOR_THEME_DARK) loads through its include chain
// 2026-dark.json -> dark_modern.json -> dark_plus.json -> dark_vs.json.
func TestLoadContributed_upstreamDefaultDark(t *testing.T) {
	t.Parallel()
	src := upstream.RequireSource(t)
	got, err := LoadContributed(context.Background(), diskFiles{}, []string{filepath.Join(src, "extensions/theme-defaults")}, "Dark 2026")
	if err != nil {
		t.Fatal(err)
	}
	if got.Label != "Dark 2026" || got.Kind != "vs-dark" {
		t.Errorf("label, kind = %q, %q", got.Label, got.Kind)
	}
	if c, _ := got.Color("foreground"); c != (color.RGBA{R: 0xbf, G: 0xbf, B: 0xbf, A: 1}) {
		t.Errorf("foreground = %v, want #bfbfbf from 2026-dark.json", c)
	}
	if len(got.TokenColors) == 0 {
		t.Error("no token colors from the include chain")
	}
}
