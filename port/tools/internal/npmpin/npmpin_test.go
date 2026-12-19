package npmpin

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinaycharlie01/gocode/port/tools/internal/pnpmlock"
)

const lockFixture = `lockfileVersion: '9.0'

overrides:
  kerberos@2.1.1>node-addon-api: 7.1.0
  kerberos@9.9.9>node-addon-api: 6.0.0
  pdfjs-dist>@napi-rs/canvas: '-'
  other@1.0.0>node-addon-api: 7.1.0

importers:

  .:
    dependencies:
      kerberos:
        specifier: 2.1.1
        version: 2.1.1
      spdlog:
        specifier: ^0.15.8
        version: 0.15.8
      certs:
        specifier: 0.3.4
        version: 0.3.4

snapshots:

  kerberos@2.1.1:
    dependencies:
      bindings: 1.5.0
      node-addon-api: 7.1.0

  spdlog@0.15.8:
    dependencies:
      bindings: 1.5.0
      node-addon-api: 7.1.0

  certs@0.3.4:
    optional: true
    dependencies:
      node-addon-api: 8.9.2

  bindings@1.5.0: {}

  node-addon-api@7.1.0: {}

  node-addon-api@8.9.2:
    optional: true
`

func fixtureLock(t *testing.T) *pnpmlock.Lock {
	t.Helper()
	l, err := pnpmlock.Parse(strings.NewReader(lockFixture))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestPinned(t *testing.T) {
	l := fixtureLock(t)
	direct := map[string]string{"kerberos": "2.1.1", "spdlog": "0.15.8"}
	closure, overrides, err := Pin(l, direct)
	if err != nil {
		t.Fatal(err)
	}
	if len(closure) != 4 {
		t.Errorf("closure = %v, want kerberos, spdlog, bindings, node-addon-api", closure)
	}
	want := map[string]any{
		"bindings":       "1.5.0",
		"node-addon-api": "7.1.0",
		"kerberos":       map[string]string{"node-addon-api": "7.1.0"},
	}
	if !reflect.DeepEqual(overrides, want) {
		t.Errorf("overrides\n got %v\nwant %v", overrides, want)
	}
}

func TestPinnedLeavesSeveralVersionsToTheCheck(t *testing.T) {
	l := fixtureLock(t)
	_, overrides, err := Pin(l, map[string]string{"spdlog": "0.15.8", "certs": "0.3.4"})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := overrides["node-addon-api"]; ok {
		t.Errorf("node-addon-api pinned to %v; the lock holds it at 7.1.0 and 8.9.2", v)
	}
}

func TestNestedOverrides(t *testing.T) {
	l := fixtureLock(t)
	closure, err := l.Closure([]string{"kerberos"})
	if err != nil {
		t.Fatal(err)
	}
	got := nestedOverrides(l, closure)
	want := map[string]map[string]string{"kerberos": {"node-addon-api": "7.1.0"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nested = %v, want %v (removals, parents outside the closure and other parent versions dropped)", got, want)
	}
}

func writePackage(t *testing.T, dir, name, version string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"` + name + `","version":"` + version + `"}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckInstalled(t *testing.T) {
	closure := []pnpmlock.Package{
		{Name: "@scope/a", Version: "1.0.0"},
		{Name: "b", Version: "2.0.0"},
		{Name: "native", Version: "3.0.0", Optional: true},
	}
	tree := func(t *testing.T, extra func(nm string)) string {
		nm := filepath.Join(t.TempDir(), "node_modules")
		writePackage(t, filepath.Join(nm, "@scope", "a"), "@scope/a", "1.0.0")
		writePackage(t, filepath.Join(nm, "b"), "b", "2.0.0")
		// Not packages: tool folders, fixtures inside a package, gyp output.
		writePackage(t, filepath.Join(nm, ".bin", "x"), "x", "9.9.9")
		writePackage(t, filepath.Join(nm, "b", "test", "fixture"), "fixture", "0.0.0")
		if err := os.MkdirAll(filepath.Join(nm, "@scope", "gyp-output"), 0o755); err != nil {
			t.Fatal(err)
		}
		if extra != nil {
			extra(nm)
		}
		return nm
	}
	t.Run("matches", func(t *testing.T) {
		if err := CheckInstalled(tree(t, nil), closure); err != nil {
			t.Error(err)
		}
	})
	t.Run("nested version outside the lock", func(t *testing.T) {
		nm := tree(t, func(nm string) {
			writePackage(t, filepath.Join(nm, "b", "node_modules", "b"), "b", "1.0.0")
		})
		err := CheckInstalled(nm, closure)
		if !errors.Is(err, ErrNotLocked) || !strings.Contains(err.Error(), "b@1.0.0") {
			t.Errorf("err = %v, want ErrNotLocked naming b@1.0.0", err)
		}
	})
	t.Run("required package missing", func(t *testing.T) {
		nm := tree(t, nil)
		if err := os.RemoveAll(filepath.Join(nm, "b")); err != nil {
			t.Fatal(err)
		}
		err := CheckInstalled(nm, closure)
		if !errors.Is(err, ErrNotLocked) || !strings.Contains(err.Error(), "missing: [b@2.0.0]") {
			t.Errorf("err = %v, want b@2.0.0 missing", err)
		}
	})
}
