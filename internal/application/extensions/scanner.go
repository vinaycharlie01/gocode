// Package extensions scans extension folders into the descriptions the
// extension host starts with.
//
// Upstream: src/vs/platform/extensionManagement/common/extensionsScannerService.ts
// at 1.151.0 (ExtensionsScanner.scanExtensionsFromLocation, scanExtension,
// translateManifest, validate, applyScanOptions and dedupExtensions for
// system extensions) and implicitActivationEvents.ts createActivationEventsMap.
// The manifest rules are in internal/domain/extension.
package extensions

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/vinaycharlie01/gocode/internal/base/jsonc"
	"github.com/vinaycharlie01/gocode/internal/base/uri"
	"github.com/vinaycharlie01/gocode/internal/domain/extension"
	"github.com/vinaycharlie01/gocode/internal/ports"
)

// Product is the version the engines.vscode ranges are checked against.
type Product struct {
	Version string // "1.151.0"
	Date    string // ISO date of the build, or ""
}

// Extension is one scanned extension.
type Extension struct {
	Description      extension.Description
	ActivationEvents []string
	Validations      []extension.Validation
	Path             string // the folder on disk
	Valid            bool
}

// Scanner reads extension folders.
type Scanner struct {
	files   ports.FileReader
	dirs    ports.DirReader
	log     *slog.Logger
	product Product
	workers int
}

// NewScanner returns a scanner. workers bounds the folders read at once;
// 0 means runtime.GOMAXPROCS(0).
func NewScanner(files ports.FileReader, dirs ports.DirReader, log *slog.Logger, product Product, workers int) *Scanner {
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	return &Scanner{files: files, dirs: dirs, log: log, product: product, workers: workers}
}

// ScanSystem scans every folder of dir as a built-in (system) extension and
// returns the valid ones, deduplicated by id and sorted by folder name, as
// scanDefaultSystemExtensions and applyScanOptions do. A folder without a
// package.json is skipped silently, as for ExtensionType.System upstream.
func (s *Scanner) ScanSystem(ctx context.Context, dir string) ([]Extension, error) {
	entries, err := s.dirs.ReadDir(ctx, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan extensions in %s: %w", dir, err)
	}
	var folders []string
	for _, e := range entries {
		if e.IsDir {
			folders = append(folders, filepath.Join(dir, e.Name))
		}
	}
	scanned, err := s.scanAll(ctx, folders)
	if err != nil {
		return nil, err
	}
	return applyScanOptions(scanned), nil
}

// scanAll scans the folders with at most s.workers at once. Results keep
// the folders' order; a nil entry is a folder that held no extension.
// Measured in BenchmarkScanSystem: the reads are I/O bound, so a pool beats
// one goroutine on a cold cache.
func (s *Scanner) scanAll(ctx context.Context, folders []string) ([]*Extension, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out := make([]*Extension, len(folders))
	jobs := make(chan int) // unbuffered: a worker takes the next index when it is free
	var wg sync.WaitGroup
	workers := min(s.workers, len(folders))
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for i := range jobs {
				out[i] = s.scanExtension(ctx, folders[i])
			}
		}()
	}
	var err error
send:
	for i := range folders {
		select {
		case jobs <- i:
		case <-ctx.Done():
			err = ctx.Err()
			break send
		}
	}
	close(jobs) // the sender closes
	wg.Wait()
	if err != nil {
		return nil, fmt.Errorf("scan extensions: %w", err)
	}
	return out, nil
}

// scanExtension is ExtensionsScanner.scanExtension for a system extension
// with validation on: read and parse package.json, default the publisher,
// translate with package.nls.json, validate, and build the description.
func (s *Scanner) scanExtension(ctx context.Context, folder string) *Extension {
	data, err := s.files.ReadFile(ctx, filepath.Join(folder, "package.json"))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.log.Error("cannot read extension manifest", "folder", folder, "error", err)
		}
		return nil
	}
	m, order, err := extension.ParseManifest(data)
	if err != nil {
		s.log.Error("invalid extension manifest", "folder", folder, "error", err)
		return nil
	}
	extension.DefaultPublisher(m)
	s.translate(ctx, folder, m)
	location := uri.File(folder)
	validations := extension.ValidateManifest(s.product.Version, s.product.Date, location.Path, m, true)
	for _, v := range validations {
		if v.Severity == extension.SeverityError {
			s.log.Error("invalid extension", "folder", folder, "error", v.Message)
		}
	}
	d := extension.NewDescription(m, extension.Origin{Location: location, Builtin: true})
	events, errs := extension.ActivationEvents(d, order)
	for _, err := range errs {
		s.log.Error("activation events", "error", err)
	}
	return &Extension{Description: d, ActivationEvents: events, Validations: validations, Path: folder, Valid: !extension.HasErrors(validations)}
}

// translate is translateManifest with no display language: package.nls.json
// is the localized bundle and there is no original one
// (findMessageBundles), so command titles stay plain strings. A bundle that
// does not parse leaves the manifest as it is.
func (s *Scanner) translate(ctx context.Context, folder string, m extension.Manifest) {
	data, err := s.files.ReadFile(ctx, filepath.Join(folder, "package.nls.json"))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.log.Warn("failed to translate manifest", "folder", folder, "error", err)
		}
		return
	}
	var messages map[string]any
	if err := jsonc.Unmarshal(data, &messages); err != nil || messages == nil {
		s.log.Error("failed to parse message bundle", "folder", folder, "error", err)
		return
	}
	if missing := extension.Localize(m, extension.Messages(messages), nil); len(missing) > 0 {
		s.log.Warn("missing message keys", "extension", m["name"], "keys", strings.Join(missing, " "))
	}
}

// applyScanOptions is applyScanOptions for system extensions: dedup by id
// (dedupExtensions with pickLatest false), drop invalid ones, sort by the
// folder's base name.
func applyScanOptions(scanned []*Extension) []Extension {
	byID := map[string]int{}
	var out []Extension
	for _, e := range scanned {
		if e == nil {
			continue
		}
		key := e.Description.Identifier().Lower
		if i, ok := byID[key]; ok {
			if !pick(out[i], *e) {
				continue
			}
			out[i] = *e
			continue
		}
		byID[key] = len(out)
		out = append(out, *e)
	}
	valid := out[:0]
	for _, e := range out {
		if e.Valid {
			valid = append(valid, e)
		}
	}
	sort.SliceStable(valid, func(i, j int) bool { return filepath.Base(valid[i].Path) < filepath.Base(valid[j].Path) })
	return valid
}

// pick is dedupExtensions' pick for two system extensions with one id: the
// new one replaces the existing one unless only the existing one is valid,
// or both are equally valid with the same version (the existing system
// extension wins).
func pick(existing, next Extension) bool {
	if existing.Valid && !next.Valid {
		return false
	}
	if existing.Valid == next.Valid {
		a, _ := existing.Description["version"].(string)
		b, _ := next.Description["version"].(string)
		if semverEqual(a, b) {
			return false
		}
	}
	return true
}

// semverEqual is node-semver eq for valid versions: equal ignoring a leading
// v and the build metadata.
func semverEqual(a, b string) bool {
	norm := func(v string) string {
		v = strings.TrimPrefix(v, "v")
		v, _, _ = strings.Cut(v, "+")
		return v
	}
	return norm(a) == norm(b)
}

// Snapshot is the extensions part of the host's init data.
type Snapshot struct {
	All              []extension.Description
	ActivationEvents map[string][]string // lower-case id to events, only non-empty
	Mine             []extension.Identifier
}

// NewSnapshot builds the host's view of the extensions: all of them, and
// every one is the host's own (a single local host runs every extension).
// The activation events map is createActivationEventsMap.
func NewSnapshot(exts []Extension) Snapshot {
	s := Snapshot{All: make([]extension.Description, 0, len(exts)), ActivationEvents: map[string][]string{}, Mine: make([]extension.Identifier, 0, len(exts))}
	for _, e := range exts {
		s.All = append(s.All, e.Description)
		id := e.Description.Identifier()
		s.Mine = append(s.Mine, id)
		if len(e.ActivationEvents) > 0 {
			s.ActivationEvents[id.Lower] = e.ActivationEvents
		}
	}
	return s
}
