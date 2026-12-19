package npmpin

import (
	"strings"

	"github.com/vinaycharlie01/gocode/port/tools/internal/pnpmlock"
)

// nestedOverrides turns upstream's pnpm overrides of the form
// "parent@version>child: version" into npm's nested form,
// {"parent": {"child": "version"}}, which Bun 1.4.4 honours (probed: kerberos
// 2.1.1 alone installs node-addon-api 6.1.0, with the nested override 7.1.0).
// Only overrides whose parent and child are both in the closure are kept;
// a "-" (remove the dependency) or a "file:" target has no npm counterpart
// and is never in the extension host's closure.
func nestedOverrides(lock *pnpmlock.Lock, closure []pnpmlock.Package) map[string]map[string]string {
	names := map[string]bool{}
	packages := map[string]bool{}
	for _, p := range closure {
		names[p.Name] = true
		packages[p.String()] = true
	}
	out := map[string]map[string]string{}
	for selector, version := range lock.Overrides {
		parent, child, ok := strings.Cut(selector, ">")
		if !ok || version == "-" || strings.HasPrefix(version, "file:") {
			continue
		}
		// "parent@version>child" applies only when the closure holds that
		// version of the parent: upstream pins @vscode/hubrpc differently
		// under different @vscode/web-editors versions.
		if i := strings.LastIndex(parent, "@"); i > 0 {
			if !packages[parent] {
				continue
			}
			parent = parent[:i]
		}
		if !names[parent] || !names[child] {
			continue
		}
		if out[parent] == nil {
			out[parent] = map[string]string{}
		}
		out[parent][child] = version
	}
	return out
}
