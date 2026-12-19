// Command genapimatrix writes port/compatibility/api.md, the compatibility
// matrix of the VS Code Extension API: one row for each function and value
// the vscode module exports (src/vscode-dts/vscode.d.ts at 1.151.0, overloads
// as one row) and one for each proposed API (vscode.proposed.*.d.ts). The
// status, gaps and evidence cells are edited by hand and kept on rerun; with
// -check it only reports rows that break the legend and fails.
//
// Usage: go run ./port/tools/generate/genapimatrix [-check]
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/vinaycharlie01/gocode/internal/upstream"
)

const matrixPath = "port/compatibility/api.md"

// Statuses are the owner's three: implemented, partially implemented,
// unsupported (port/ledger.md, Decisions, "1:1 mission").
var statuses = map[string]bool{"implemented": true, "partial": true, "unsupported": true}

// Row is one API of the matrix.
type Row struct {
	API      string
	Kind     string
	Status   string
	Gaps     string
	Evidence string
}

var (
	namespaceLine = regexp.MustCompile(`^\texport namespace ([A-Za-z0-9_]+) \{`)
	memberLine    = regexp.MustCompile(`^\t\texport (function|const|let) ([A-Za-z0-9_]+)`)
	topLevelLine  = regexp.MustCompile(`^\texport (function|const|let) ([A-Za-z0-9_]+)`)
	proposedFile  = regexp.MustCompile(`^vscode\.proposed\.([A-Za-z0-9_]+)\.d\.ts$`)
)

// ParseAPI lists the exported functions and values of vscode.d.ts: those of
// each top-level namespace as "namespace.name", top-level ones as "name".
func ParseAPI(r io.Reader) ([]Row, error) {
	seen := map[string]bool{}
	var rows []Row
	namespace := ""
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if m := namespaceLine.FindStringSubmatch(line); m != nil {
			namespace = m[1]
			continue
		}
		if line == "\t}" {
			namespace = ""
			continue
		}
		var kind, name string
		if m := memberLine.FindStringSubmatch(line); m != nil && namespace != "" {
			kind, name = m[1], namespace+"."+m[2]
		} else if m := topLevelLine.FindStringSubmatch(line); m != nil && namespace == "" {
			kind, name = m[1], m[2]
		} else {
			continue
		}
		if kind == "let" {
			kind = "const"
		}
		if !seen[name] {
			seen[name] = true
			rows = append(rows, Row{API: name, Kind: kind, Status: "unsupported"})
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read vscode.d.ts: %w", err)
	}
	return rows, nil
}

// ProposedAPIs lists the proposals of src/vscode-dts, one row each.
func ProposedAPIs(dir string) ([]Row, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	var rows []Row
	for _, e := range entries {
		if m := proposedFile.FindStringSubmatch(e.Name()); m != nil {
			rows = append(rows, Row{API: "proposed/" + m[1], Kind: "proposal", Status: "unsupported"})
		}
	}
	return rows, nil
}

// ReadMatrix reads the rows of an existing matrix file.
func ReadMatrix(r io.Reader) (map[string]Row, error) {
	rows := map[string]Row{}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if len(cells) != 5 {
			return nil, fmt.Errorf("row %q: want 5 cells, have %d", line, len(cells))
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		api := strings.Trim(cells[0], "`")
		rows[api] = Row{API: api, Kind: cells[1], Status: cells[2], Gaps: cells[3], Evidence: cells[4]}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read matrix: %w", err)
	}
	return rows, nil
}

// Check returns the rows that break the legend: an unknown status, a
// partial row without a gap, a row above unsupported without evidence, or an
// implemented row with an open gap.
func Check(rows []Row) []error {
	var errs []error
	for _, r := range rows {
		switch {
		case !statuses[r.Status]:
			errs = append(errs, fmt.Errorf("%s: unknown status %q", r.API, r.Status))
		case r.Status != "unsupported" && r.Evidence == "":
			errs = append(errs, fmt.Errorf("%s: %s without evidence (a test with a real extension)", r.API, r.Status))
		case r.Status == "partial" && r.Gaps == "":
			errs = append(errs, fmt.Errorf("%s: partial without a gap", r.API))
		case r.Status == "implemented" && r.Gaps != "":
			errs = append(errs, fmt.Errorf("%s: implemented with an open gap", r.API))
		}
	}
	return errs
}

// Merge keeps the hand-edited cells of old for every generated row.
func Merge(generated []Row, old map[string]Row) []Row {
	out := make([]Row, 0, len(generated))
	for _, g := range generated {
		if o, ok := old[g.API]; ok {
			g.Status, g.Gaps, g.Evidence = o.Status, o.Gaps, o.Evidence
		}
		out = append(out, g)
	}
	return out
}

func write(w io.Writer, rows []Row) error {
	counts := map[string]int{}
	for _, r := range rows {
		counts[r.Status]++
	}
	var b strings.Builder
	b.WriteString("# Extension API compatibility matrix\n\n")
	fmt.Fprintf(&b, "Generated by `go run ./port/tools/generate/genapimatrix` from VS Code %s's `src/vscode-dts`: one row for each function and value the `vscode` module exports (`vscode.d.ts`, overloads as one row) and one for each proposed API. Status, gaps and evidence are edited by hand and kept on rerun; `go run ./port/tools/generate/genapimatrix -check` fails on a row that breaks the legend.\n\n", upstream.Version)
	b.WriteString("Status: `implemented` (behaves as in VS Code 1.151.0, proven by the evidence: a test that runs a real VS Code extension, a built-in one of `upstream/extensions` or one from the gallery, not a fixture written for the test), `partial` (works with the listed gaps, evidence as above), `unsupported` (not yet: calling it fails or does nothing on the Go side). Classes, enums and interfaces are not rows: they live in the host's own code and work wherever the functions that take them do.\n\n")
	fmt.Fprintf(&b, "Counts: %d APIs, %d implemented, %d partial, %d unsupported.\n\n", len(rows), counts["implemented"], counts["partial"], counts["unsupported"])
	b.WriteString("| API | kind | status | gaps | evidence |\n|---|---|---|---|---|\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s |\n", r.API, r.Kind, r.Status, r.Gaps, r.Evidence)
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write matrix: %w", err)
	}
	return nil
}

func run(check bool) error {
	src, err := upstream.Source()
	if err != nil {
		return fmt.Errorf("find upstream: %w", err)
	}
	dts := filepath.Join(src, "src", "vscode-dts")
	f, err := os.Open(filepath.Join(dts, "vscode.d.ts"))
	if err != nil {
		return fmt.Errorf("open vscode.d.ts: %w", err)
	}
	api, err := ParseAPI(f)
	if closeErr := f.Close(); closeErr != nil && err == nil {
		err = fmt.Errorf("close vscode.d.ts: %w", closeErr)
	}
	if err != nil {
		return err
	}
	proposed, err := ProposedAPIs(dts)
	if err != nil {
		return err
	}
	sort.Slice(proposed, func(i, j int) bool { return proposed[i].API < proposed[j].API })
	generated := append(api, proposed...)

	old := map[string]Row{}
	if existing, err := os.Open(matrixPath); err == nil {
		old, err = ReadMatrix(existing)
		if closeErr := existing.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close matrix: %w", closeErr)
		}
		if err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("open matrix: %w", err)
	}
	rows := Merge(generated, old)
	if errs := Check(rows); len(errs) > 0 {
		return fmt.Errorf("matrix breaks the legend: %w", errors.Join(errs...))
	}
	if check {
		fmt.Printf("%d APIs, legend holds\n", len(rows))
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(matrixPath), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(matrixPath), err)
	}
	out, err := os.Create(matrixPath)
	if err != nil {
		return fmt.Errorf("create matrix: %w", err)
	}
	if err := write(out, rows); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close matrix: %w", err)
	}
	fmt.Printf("%s: %d APIs\n", matrixPath, len(rows))
	return nil
}

func main() {
	check := flag.Bool("check", false, "only check the matrix against the legend")
	flag.Parse()
	if err := run(*check); err != nil {
		slog.Error("genapimatrix", "error", err)
		os.Exit(1)
	}
}
