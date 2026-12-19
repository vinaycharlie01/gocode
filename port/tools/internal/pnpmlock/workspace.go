package pnpmlock

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// ParsePackageExtensions reads the packageExtensions table of a
// pnpm-workspace.yaml: package selector to the dependencies pnpm adds to its
// manifest ("@vscode/extension-telemetry" to {"@microsoft/applicationinsights-common": "^3.3.4"}).
// npm and Bun have no such setting, so an installer adds them itself.
func ParsePackageExtensions(r io.Reader) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	sc := bufio.NewScanner(r)
	in, pkg, kind := false, "", ""
	for n := 1; sc.Scan(); n++ {
		s := sc.Text()
		trimmed := strings.TrimLeft(s, " ")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(s) - len(trimmed)
		if indent == 0 {
			in = strings.TrimSpace(s) == "packageExtensions:"
			continue
		}
		if !in {
			continue
		}
		k, v, ok := splitKey(trimmed)
		if !ok {
			return nil, fmt.Errorf("line %d: %w: %q", n, ErrSyntax, s)
		}
		switch indent {
		case 2:
			pkg, kind = k, ""
		case 4:
			kind = k
		case 6:
			if pkg == "" || kind == "" {
				return nil, fmt.Errorf("line %d: %w: %q", n, ErrSyntax, s)
			}
			if kind != "dependencies" && kind != "optionalDependencies" {
				continue // peer dependencies and metadata do not change what is installed
			}
			if out[pkg] == nil {
				out[pkg] = map[string]string{}
			}
			out[pkg][k] = v
		default:
			return nil, fmt.Errorf("line %d: %w: %q", n, ErrSyntax, s)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read pnpm-workspace: %w", err)
	}
	return out, nil
}
