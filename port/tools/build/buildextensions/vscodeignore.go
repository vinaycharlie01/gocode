package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// noWildcardInLastSegment is the test of createVscodeignoreFilter for a
// pattern that also names the files in a folder of that name.
var noWildcardInLastSegment = regexp.MustCompile(`(^|/)[^/]*\*[^/]*$`)

// vscodeignoreFilter ports createVscodeignoreFilter (build/lib/extensions.ts):
// whether the .vscodeignore of the extension at dir packages filePath (a
// path with / separators relative to the extension folder). A file is
// packaged unless a pattern ignores it, and a negated pattern packages it
// again.
func vscodeignoreFilter(dir string) (func(filePath string) bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, ".vscodeignore"))
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read .vscodeignore: %w", err)
	}
	return newVscodeignoreFilter(string(data)), nil
}

func newVscodeignoreFilter(content string) func(string) bool {
	var patterns []string
	for _, line := range regexp.MustCompile(`[\r\n]`).Split(content, -1) {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			patterns = append(patterns, line)
		}
	}
	all := append([]string(nil), patterns...)
	for _, p := range patterns {
		if noWildcardInLastSegment.MatchString(p) {
			continue
		}
		if strings.HasSuffix(p, "/") {
			all = append(all, p+"**")
		} else {
			all = append(all, p+"/**")
		}
	}
	var ignored, negated []string
	for _, p := range all {
		if n, ok := strings.CutPrefix(p, "!"); ok {
			negated = append(negated, n)
		} else {
			ignored = append(ignored, p)
		}
	}
	return func(filePath string) bool {
		return !matchAny(filePath, ignored) || matchAny(filePath, negated)
	}
}

func matchAny(filePath string, patterns []string) bool {
	for _, p := range patterns {
		if minimatch(filePath, p) {
			return true
		}
	}
	return false
}

// minimatch is minimatch(filePath, pattern, { dot: true }) for the patterns
// upstream's .vscodeignore files use: segments with * ? and [...], braces,
// and ** for any number of folders. As in minimatch 10, a trailing ** needs
// at least one segment ("a/**" does not match "a"), and a pattern without a
// slash matches only at the top ("*.map" does not match "d/x.map").
func minimatch(filePath, pattern string) bool {
	for _, p := range expandBraces(pattern) {
		if matchSegments(strings.Split(filePath, "/"), strings.Split(p, "/")) {
			return true
		}
	}
	return false
}

func matchSegments(name, pat []string) bool {
	if len(pat) == 0 {
		return len(name) == 0
	}
	if pat[0] == "**" {
		if len(pat) == 1 {
			return len(name) > 0
		}
		for i := 0; i <= len(name); i++ {
			if matchSegments(name[i:], pat[1:]) {
				return true
			}
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], name[0])
	return err == nil && ok && matchSegments(name[1:], pat[1:])
}

// expandBraces expands the first {a,b} group, recursively.
func expandBraces(p string) []string {
	open := strings.IndexByte(p, '{')
	if open < 0 {
		return []string{p}
	}
	end := strings.IndexByte(p[open:], '}')
	if end < 0 {
		return []string{p}
	}
	end += open
	var out []string
	for _, alt := range strings.Split(p[open+1:end], ",") {
		out = append(out, expandBraces(p[:open]+alt+p[end+1:])...)
	}
	return out
}

// unusedTypeScriptLibFiles and isPackagedTypeScriptFile port the filter of
// the TypeScript that the built-in extensions share (build/lib/extensions.ts).
var unusedTypeScriptLibFiles = map[string]bool{
	"tsc.js": true, "_tsc.js": true, "tsc6.js": true, "_tsc6.js": true,
	"typescriptServices.js": true, "_typescriptServices.js": true,
}

var libDeclaration = regexp.MustCompile(`^lib\..*\.d\.ts$`)

func isPackagedTypeScriptFile(relativePath string) bool {
	parts := strings.Split(relativePath, "/")
	first := parts[0]
	if relativePath == "" || (first == "package.json" && len(parts) == 1) {
		return true
	}
	if first != "lib" {
		return false
	}
	if len(parts) == 1 || len(parts) > 2 {
		return true
	}
	second := parts[1]
	if unusedTypeScriptLibFiles[second] {
		return false
	}
	return !strings.HasSuffix(second, ".d.ts") || second == "lib.d.ts" || libDeclaration.MatchString(second) || second == "protocol.d.ts" || second == "typescript.d.ts"
}
