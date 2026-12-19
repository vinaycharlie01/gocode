// Package ledger reads and writes the Units table of port/ledger/units.
package ledger

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Dir is the Units table directory, relative to the repository root.
const Dir = "port/ledger/units"

// Header is the table header every units file carries.
const Header = "| id | area | milestone | status | gaps | evidence |\n|----|------|-----------|--------|------|----------|\n"

// Statuses are the allowed row states (port/ledger.md "Units").
var Statuses = map[string]bool{"todo": true, "stub": true, "ported": true, "verified": true, "removed": true, "n/a": true}

// Files maps an area to its units file.
var Files = map[string]string{
	"extension host seam":         "seam.md",
	"MainThread* shape (Go side)": "mainthread.md",
	"src/vs/base":                 "base.md",
	"src/vs/platform":             "platform.md",
	"src/vs/editor":               "editor.md",
	"src/vs/editor/contrib":       "editor-contrib.md",
	"workbench part":              "workbench-parts.md",
	"workbench service":           "workbench-services.md",
	"workbench contribution":      "workbench-contrib.md",
	"built-in extension":          "extensions.md",
	"cross-cutting check":         "checks.md",
}

// Row is one unit.
type Row struct {
	ID, Area, Milestone, Status, Gaps, Evidence string
}

func (r Row) String() string {
	return fmt.Sprintf("| %s | %s | %s | %s | %s | %s |", r.ID, r.Area, r.Milestone, r.Status, r.Gaps, r.Evidence)
}

// Parse splits a table line into a row. Evidence may hold '|', so it takes
// the rest of the line after the fifth separator.
func Parse(line string) (Row, error) {
	body, ok := strings.CutPrefix(line, "| ")
	if !ok {
		return Row{}, fmt.Errorf("not a row: %q", line)
	}
	body, ok = strings.CutSuffix(body, " |")
	if !ok {
		body = strings.TrimSuffix(body, "|")
	}
	cells := strings.SplitN(body, " | ", 6)
	if len(cells) != 6 {
		return Row{}, fmt.Errorf("row has %d cells, want 6: %q", len(cells), line)
	}
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return Row{cells[0], cells[1], cells[2], cells[3], cells[4], cells[5]}, nil
}

// Read returns every row of the units files under root, with the file each
// came from.
func Read(root string) ([]Row, map[string]string, error) {
	paths, err := filepath.Glob(filepath.Join(root, Dir, "*.md"))
	if err != nil {
		return nil, nil, fmt.Errorf("list units: %w", err)
	}
	sort.Strings(paths)
	var rows []Row
	from := map[string]string{}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, fmt.Errorf("read units: %w", err)
		}
		s := bufio.NewScanner(bytes.NewReader(content))
		s.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for s.Scan() {
			line := s.Text()
			if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| id |") {
				continue
			}
			row, err := Parse(line)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", path, err)
			}
			rows = append(rows, row)
			from[row.ID] = filepath.Base(path)
		}
		if err := s.Err(); err != nil {
			return nil, nil, fmt.Errorf("scan %s: %w", path, err)
		}
	}
	return rows, from, nil
}

// Check returns every place the rows break the legend of port/ledger.md.
func Check(rows []Row) []string {
	var problems []string
	seen := map[string]bool{}
	for _, r := range rows {
		switch {
		case seen[r.ID]:
			problems = append(problems, r.ID+": duplicate row")
		case !Statuses[r.Status]:
			problems = append(problems, fmt.Sprintf("%s: unknown status %q", r.ID, r.Status))
		case r.Status == "ported" && r.Gaps == "":
			problems = append(problems, r.ID+": ported with no gap (a ported row lists what it still lacks)")
		case r.Status == "verified" && r.Evidence == "":
			problems = append(problems, r.ID+": verified with no evidence (name the check that passed)")
		case r.Status == "verified" && strings.Contains(r.Gaps, "[3 "):
			problems = append(problems, r.ID+": verified with an open class 3 gap")
		case r.Status == "stub" && r.Gaps == "":
			problems = append(problems, r.ID+": stub with no gap")
		}
		if _, ok := Files[r.Area]; !ok {
			problems = append(problems, fmt.Sprintf("%s: unknown area %q", r.ID, r.Area))
		}
		seen[r.ID] = true
	}
	return problems
}
