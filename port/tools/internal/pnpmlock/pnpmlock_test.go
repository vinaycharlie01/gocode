package pnpmlock

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinaycharlie01/gocode/internal/upstream"
)

const fixture = `lockfileVersion: '9.0'

importers:
  .:
    dependencies:
      '@pnpm/exe':
        specifier: 1.0.0
        version: 1.0.0

---
lockfileVersion: '9.0'

overrides:
  koffi: 3.2.1
  '@a/b@1>c': 2.0.0

importers:

  .:
    dependencies:
      agent:
        specifier: ^1.0.0
        version: 1.2.0(peer@3.0.0)
      local:
        specifier: link:./local
        version: link:./local
    optionalDependencies:
      native:
        specifier: 2.0.0
        version: 2.0.0

  build:
    devDependencies:
      tool:
        specifier: 1.0.0
        version: 1.0.0

packages:

  agent@1.2.0:
    resolution: {integrity: sha512-x}

snapshots:

  agent@1.2.0(peer@3.0.0):
    dependencies:
      debug: 4.4.3
      width-cjs: width@4.2.3
    optionalDependencies:
      native: 2.0.0
    transitivePeerDependencies:
      - supports-color

  debug@4.4.3: {}

  native@2.0.0:
    optional: true
    dependencies:
      debug: 4.4.3
      bindings: 1.5.0

  bindings@1.5.0:
    optional: true

  width@4.2.3: {}

  tool@1.0.0: {}
`

func TestParse(t *testing.T) {
	l, err := Parse(strings.NewReader(fixture))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("last document wins", func(t *testing.T) {
		if _, ok := l.Importers["."]["@pnpm/exe"]; ok {
			t.Error("first document leaked into the lock")
		}
	})
	t.Run("importers", func(t *testing.T) {
		want := Dependency{Specifier: "^1.0.0", Version: "1.2.0(peer@3.0.0)", Kind: "dependencies"}
		if got := l.Importers["."]["agent"]; got != want {
			t.Errorf("agent = %+v, want %+v", got, want)
		}
		if got := l.Importers["."]["native"].Kind; got != "optionalDependencies" {
			t.Errorf("native kind = %q", got)
		}
		if got := l.Importers["build"]["tool"].Version; got != "1.0.0" {
			t.Errorf("build tool = %q", got)
		}
	})
	t.Run("overrides", func(t *testing.T) {
		want := map[string]string{"koffi": "3.2.1", "@a/b@1>c": "2.0.0"}
		if !reflect.DeepEqual(l.Overrides, want) {
			t.Errorf("overrides = %v", l.Overrides)
		}
	})
	t.Run("version strips peers", func(t *testing.T) {
		if v, _ := l.Version("agent"); v != "1.2.0" {
			t.Errorf("Version(agent) = %q", v)
		}
	})
	t.Run("closure", func(t *testing.T) {
		got, err := l.Closure([]string{"agent", "local", "native"})
		if err != nil {
			t.Fatal(err)
		}
		want := []Package{
			{Name: "agent", Version: "1.2.0"},
			{Name: "bindings", Version: "1.5.0", Optional: true},
			{Name: "debug", Version: "4.4.3"},
			{Name: "native", Version: "2.0.0", Optional: true},
			{Name: "width", Version: "4.2.3"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("closure\n got %v\nwant %v", got, want)
		}
	})
	t.Run("unknown root", func(t *testing.T) {
		if _, err := l.Closure([]string{"missing"}); err == nil {
			t.Error("no error for a package outside the root importer")
		}
	})
}

func TestParseRejects(t *testing.T) {
	tests := []struct{ name, in string }{
		{"no version", "importers:\n"},
		{"other version", "lockfileVersion: '6.0'\n"},
		{"bad snapshot line", "lockfileVersion: '9.0'\nsnapshots:\n  a@1.0.0:\n    dependencies:\n      just text\n"},
		{"deep snapshot line", "lockfileVersion: '9.0'\nsnapshots:\n  a@1.0.0:\n        x: y\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Parse(strings.NewReader(tt.in)); err == nil {
				t.Error("no error")
			}
		})
	}
	t.Run("syntax error is ErrSyntax", func(t *testing.T) {
		_, err := Parse(strings.NewReader(tests[2].in))
		if !errors.Is(err, ErrSyntax) {
			t.Errorf("err = %v, want ErrSyntax", err)
		}
	})
}

// TestUpstreamLock reads upstream's own lockfile, the one buildexthost pins to.
func TestUpstreamLock(t *testing.T) {
	src := upstream.RequireSource(t)
	f, err := os.Open(filepath.Join(src, "pnpm-lock.yaml"))
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	l, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := l.Version("undici"); !ok || v != "7.30.5" {
		t.Errorf("undici = %q, %v; 1.151.0 resolves 7.30.5", v, ok)
	}
	got, err := l.Closure([]string{"@vscode/proxy-agent"})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, p := range got {
		found[p.String()] = true
	}
	for _, want := range []string{"@vscode/proxy-agent@0.47.0", "undici@7.30.5", "agent-base@7.1.4"} {
		if !found[want] {
			t.Errorf("closure of @vscode/proxy-agent misses %s", want)
		}
	}
}

func TestClosureOfImporter(t *testing.T) {
	l, err := Parse(strings.NewReader(fixture))
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.ClosureOf("build", []string{"tool"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []Package{{Name: "tool", Version: "1.0.0"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("ClosureOf(build) = %v, want %v", got, want)
	}
	if _, err := l.ClosureOf("none", []string{"tool"}); err == nil {
		t.Error("ClosureOf of a missing importer: no error")
	}
	if _, err := l.ClosureOf(".", []string{"tool"}); err == nil {
		t.Error("ClosureOf(.) of build's dependency: no error")
	}
	if v, ok := l.VersionIn("build", "tool"); !ok || v != "1.0.0" {
		t.Errorf("VersionIn(build, tool) = %q, %v", v, ok)
	}
}

func TestDependencyOf(t *testing.T) {
	l, err := Parse(strings.NewReader(fixture))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		pkg  Package
		dep  string
		want string
		ok   bool
	}{
		{"through a peer suffix", Package{Name: "agent", Version: "1.2.0"}, "debug", "4.4.3", true},
		{"an alias", Package{Name: "agent", Version: "1.2.0"}, "width-cjs", "4.2.3", true},
		{"optional", Package{Name: "agent", Version: "1.2.0"}, "native", "2.0.0", true},
		{"not a dependency", Package{Name: "agent", Version: "1.2.0"}, "tool", "", false},
		{"unknown package", Package{Name: "agent", Version: "9.9.9"}, "debug", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := l.DependencyOf(tt.pkg, tt.dep)
			if got != tt.want || ok != tt.ok {
				t.Errorf("DependencyOf = %q, %v; want %q, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestParsePackageExtensions(t *testing.T) {
	const ws = `packages:
  - extensions
overrides:
  koffi: 3.2.1
# a comment
packageExtensions:
  '@vscode/extension-telemetry':
    dependencies:
      '@microsoft/applicationinsights-common': ^3.3.4
    peerDependencies:
      tslib: '*'
patchedDependencies:
  foundry-local-sdk: build/npm/patches/foundry-local-sdk.patch
`
	got, err := ParsePackageExtensions(strings.NewReader(ws))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]string{"@vscode/extension-telemetry": {"@microsoft/applicationinsights-common": "^3.3.4"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if _, err := ParsePackageExtensions(strings.NewReader("packageExtensions:\n      orphan: 1\n")); !errors.Is(err, ErrSyntax) {
		t.Errorf("orphan dependency: err = %v, want ErrSyntax", err)
	}
}

func TestUpstreamWorkspace(t *testing.T) {
	src := upstream.RequireSource(t)
	f, err := os.Open(filepath.Join(src, "pnpm-workspace.yaml"))
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	got, err := ParsePackageExtensions(f)
	if err != nil {
		t.Fatal(err)
	}
	if v := got["@vscode/extension-telemetry"]["@microsoft/applicationinsights-common"]; v == "" {
		t.Errorf("upstream's packageExtensions miss @microsoft/applicationinsights-common: %v", got)
	}
}
