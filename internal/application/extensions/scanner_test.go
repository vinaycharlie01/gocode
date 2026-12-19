package extensions

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vinaycharlie01/gocode/internal/ports"
	"github.com/vinaycharlie01/gocode/internal/upstream"
)

var product = Product{Version: upstream.Version}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newScanner(log *bytes.Buffer, workers int) *Scanner {
	return NewScanner(osFiles{}, osFiles{}, slog.New(slog.NewTextHandler(log, nil)), product, workers)
}

func TestScanSystem(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "b-lang", "package.json"), `{"name":"lang","publisher":"vscode","version":"1.0.0","engines":{"vscode":"*"},
		"displayName":"%displayName%","contributes":{"languages":[{"id":"x","configuration":"./c.json"}]}}`)
	write(t, filepath.Join(dir, "b-lang", "package.nls.json"), "// comments are allowed\n{\"displayName\": \"Language X\",}")
	write(t, filepath.Join(dir, "a-code", "package.json"), `{"name":"code","publisher":"vscode","version":"1.0.0","engines":{"vscode":"^1.200.0"},
		"main":"./out/main","activationEvents":["onStartupFinished"],"contributes":{"commands":[{"command":"code.run","title":"Run"}]}}`)
	write(t, filepath.Join(dir, "c-invalid", "package.json"), `{"name":"broken","publisher":"vscode","version":"one","engines":{"vscode":"*"}}`)
	write(t, filepath.Join(dir, "d-notjson", "package.json"), `{`)
	write(t, filepath.Join(dir, "e-empty", "README.md"), "no manifest")
	write(t, filepath.Join(dir, "file.txt"), "not a folder")

	var log bytes.Buffer
	got, err := newScanner(&log, 2).ScanSystem(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range got {
		ids = append(ids, e.Description.ID())
	}
	if want := []string{"vscode.code", "vscode.lang"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want %v (sorted by folder; invalid, unparsable and empty folders out)\n%s", ids, want, &log)
	}
	t.Run("built-ins skip the engine check", func(t *testing.T) {
		if !got[0].Valid {
			t.Error("a built-in with a newer engine range is invalid")
		}
	})
	t.Run("activation events", func(t *testing.T) {
		if want := []string{"onStartupFinished", "onCommand:code.run"}; !reflect.DeepEqual(got[0].ActivationEvents, want) {
			t.Errorf("events = %v, want %v", got[0].ActivationEvents, want)
		}
		if len(got[1].ActivationEvents) != 0 {
			t.Errorf("declarative extension has events %v", got[1].ActivationEvents)
		}
	})
	t.Run("translated with package.nls.json", func(t *testing.T) {
		if got[1].Description["displayName"] != "Language X" {
			t.Errorf("displayName = %v", got[1].Description["displayName"])
		}
	})
	t.Run("description", func(t *testing.T) {
		d := got[1].Description
		if d["isBuiltin"] != true || d["extensionLocation"] == nil {
			t.Errorf("isBuiltin %v, extensionLocation %v", d["isBuiltin"], d["extensionLocation"])
		}
	})
	t.Run("errors are logged", func(t *testing.T) {
		for _, want := range []string{"Extension version is not semver compatible.", "invalid extension manifest"} {
			if !strings.Contains(log.String(), want) {
				t.Errorf("log misses %q:\n%s", want, &log)
			}
		}
	})
	t.Run("snapshot", func(t *testing.T) {
		s := NewSnapshot(got)
		if len(s.All) != 2 || len(s.Mine) != 2 {
			t.Errorf("snapshot has %d extensions, %d mine", len(s.All), len(s.Mine))
		}
		if _, ok := s.ActivationEvents["vscode.lang"]; ok {
			t.Error("an extension without events is in the map")
		}
		if len(s.ActivationEvents["vscode.code"]) != 2 {
			t.Errorf("events map = %v", s.ActivationEvents)
		}
	})
}

func TestScanSystemDedup(t *testing.T) {
	ext := func(version string) string {
		return `{"name":"same","publisher":"vscode","version":"` + version + `","engines":{"vscode":"*"}}`
	}
	tests := []struct {
		name       string
		a, b       string
		wantFolder string
	}{
		{"same version keeps the first", ext("1.0.0"), ext("1.0.0"), "a"},
		{"other version replaces", ext("1.0.0"), ext("2.0.0"), "b"},
		{"a valid one is kept over an invalid one", ext("1.0.0"), ext("bad"), "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, filepath.Join(dir, "a", "package.json"), tt.a)
			write(t, filepath.Join(dir, "b", "package.json"), tt.b)
			var log bytes.Buffer
			got, err := newScanner(&log, 1).ScanSystem(context.Background(), dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || filepath.Base(got[0].Path) != tt.wantFolder {
				t.Errorf("got %v, want the one in %s", got, tt.wantFolder)
			}
		})
	}
}

func TestScanSystemMissingFolder(t *testing.T) {
	var log bytes.Buffer
	got, err := newScanner(&log, 0).ScanSystem(context.Background(), filepath.Join(t.TempDir(), "none"))
	if err != nil || got != nil {
		t.Errorf("got %v, %v; a missing folder has no extensions", got, err)
	}
}

func TestScanSystemCancelled(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a", "b", "c", "d"} {
		write(t, filepath.Join(dir, n, "package.json"), `{"name":"`+n+`","version":"1.0.0","engines":{"vscode":"*"}}`)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before := runtime.NumGoroutine()
	var log bytes.Buffer
	_, err := newScanner(&log, 2).ScanSystem(ctx, dir)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	// Every worker has exited when ScanSystem returns.
	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		t.Errorf("%d goroutines after, %d before", n, before)
	}
}

// TestScanUpstreamBuiltins scans upstream's own extensions folder: every
// folder with a package.json is a valid built-in, and the well-known ones
// carry the activation events their contributions imply.
func TestScanUpstreamBuiltins(t *testing.T) {
	src := upstream.RequireSource(t)
	var log bytes.Buffer
	got, err := newScanner(&log, 0).ScanSystem(context.Background(), filepath.Join(src, "extensions"))
	if err != nil {
		t.Fatal(err)
	}
	manifests, err := filepath.Glob(filepath.Join(src, "extensions", "*", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(manifests) {
		t.Errorf("%d extensions from %d manifests\n%s", len(got), len(manifests), &log)
	}
	if strings.Contains(log.String(), "level=ERROR") {
		t.Errorf("errors while scanning upstream's built-ins:\n%s", &log)
	}
	byID := map[string]Extension{}
	for _, e := range got {
		byID[e.Description.ID()] = e
	}
	git, ok := byID["vscode.git"]
	if !ok {
		t.Fatal("vscode.git not scanned")
	}
	if !contains(git.ActivationEvents, "onCommand:git.clone") {
		t.Errorf("vscode.git events miss onCommand:git.clone: %v", git.ActivationEvents[:min(8, len(git.ActivationEvents))])
	}
	if title, _ := git.Description["displayName"].(string); title == "" || strings.HasPrefix(title, "%") {
		t.Errorf("vscode.git displayName %q is not translated", title)
	}
	if ts, ok := byID["vscode.typescript-language-features"]; ok && !contains(ts.ActivationEvents, "onLanguage:typescript") {
		t.Errorf("typescript-language-features events miss onLanguage:typescript: %v", ts.ActivationEvents)
	}
	t.Logf("%d built-in extensions", len(got))
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// BenchmarkScanSystem measures scanning upstream's built-ins with one
// worker and with the default pool, the reason scanAll uses a pool.
func BenchmarkScanSystem(b *testing.B) {
	src := upstream.RequireSource(b)
	dir := filepath.Join(src, "extensions")
	for _, workers := range []int{1, runtime.GOMAXPROCS(0)} {
		b.Run("workers="+strconv.Itoa(workers), func(b *testing.B) {
			s := NewScanner(osFiles{}, osFiles{}, slog.New(slog.DiscardHandler), product, workers)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := s.ScanSystem(context.Background(), dir); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// osFiles is the test's FileReader and DirReader: the application core may
// not import the disk adapter, which has its own tests.
type osFiles struct{}

func (osFiles) ReadFile(_ context.Context, path string) ([]byte, error) {
	return os.ReadFile(path)
}

func (osFiles) ReadDir(_ context.Context, path string) ([]ports.DirEntry, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]ports.DirEntry, 0, len(entries))
	for _, e := range entries {
		st, err := os.Stat(filepath.Join(path, e.Name()))
		out = append(out, ports.DirEntry{Name: e.Name(), IsDir: err == nil && st.IsDir()})
	}
	return out, nil
}
