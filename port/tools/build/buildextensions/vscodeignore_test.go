package main

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/vinaycharlie01/gocode/internal/upstream"
)

func filter(files []string, keep func(string) bool) []string {
	out := []string{}
	for _, f := range files {
		if keep(f) {
			out = append(out, f)
		}
	}
	return out
}

// The cases below are build/lib/test/extensions.test.ts of 1.151.0.
func TestIsPackagedTypeScriptFile(t *testing.T) {
	files := []string{"", "package.json", "README.md", "bin/tsc", "lib", "lib/typescript.js", "lib/tsserver.js", "lib/_tsserver.js", "lib/typesMap.json", "lib/tsc.js", "lib/_tsc.js", "lib/tsc6.js", "lib/typescriptServices.js", "lib/lib.d.ts", "lib/lib.es2015.d.ts", "lib/typescript.d.ts", "lib/protocol.d.ts", "lib/tsserverlibrary.d.ts", "lib/cs", "lib/cs/diagnosticMessages.generated.json"}
	want := []string{"", "package.json", "lib", "lib/typescript.js", "lib/tsserver.js", "lib/_tsserver.js", "lib/typesMap.json", "lib/lib.d.ts", "lib/lib.es2015.d.ts", "lib/typescript.d.ts", "lib/protocol.d.ts", "lib/cs", "lib/cs/diagnosticMessages.generated.json"}
	if got := filter(files, isPackagedTypeScriptFile); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestVscodeignoreFilter(t *testing.T) {
	tests := []struct {
		name         string
		vscodeignore string
		files, want  []string
	}{
		{
			name: "selects only the negated files of a dependency when everything else is ignored",
			vscodeignore: strings.Join([]string{
				"**",
				"node_modules/@github/copilot/index.js",
				"node_modules/@github/copilot/prebuilds/**",
				"# Comments are skipped",
				"!node_modules/@github/copilot/package.json",
				"!node_modules/@github/copilot/sdk/*.js",
				"!node_modules/@github/copilot/sdk/prebuilds/*/*.node",
				"!node_modules/@github/copilot/sdk/prebuilds/*/spawn-helper",
				"!node_modules/@github/copilot/sdk/tgrep/bin/*/**",
			}, "\n"),
			files: []string{
				"node_modules/@github/copilot/package.json",
				"node_modules/@github/copilot/README.md",
				"node_modules/@github/copilot/index.js",
				"node_modules/@github/copilot/prebuilds/darwin-arm64/pty.node",
				"node_modules/@github/copilot/sharp/index.js",
				"node_modules/@github/copilot/sdk/index.js",
				"node_modules/@github/copilot/sdk/index.d.ts",
				"node_modules/@github/copilot/sdk/worker/worker.js",
				"node_modules/@github/copilot/sdk/prebuilds/darwin-arm64/runtime.node",
				"node_modules/@github/copilot/sdk/prebuilds/darwin-arm64/spawn-helper",
				"node_modules/@github/copilot/sdk/prebuilds/darwin-arm64/runtime.pdb",
				"node_modules/@github/copilot/sdk/tgrep/bin/linux-x64/tgrep",
			},
			want: []string{
				"node_modules/@github/copilot/package.json",
				"node_modules/@github/copilot/sdk/index.js",
				"node_modules/@github/copilot/sdk/prebuilds/darwin-arm64/runtime.node",
				"node_modules/@github/copilot/sdk/prebuilds/darwin-arm64/spawn-helper",
				"node_modules/@github/copilot/sdk/tgrep/bin/linux-x64/tgrep",
			},
		},
		{
			name:         "matches like vsce: folder names relative to the extension, negated patterns over ignored ones, CRLF line endings",
			vscodeignore: "src\r\nbuild/\r\n*.map\r\n!assets/\r\nassets/large.png\r\n",
			files: []string{
				"src/extension.ts",
				"build/Release/native.node",
				"extension.js.map",
				"dist/extension.js",
				"assets/large.png",
				"assets/icon.png",
				"node_modules/dependency/src/index.js",
				"node_modules/dependency/build/Release/native.node",
			},
			want: []string{
				"dist/extension.js",
				"assets/large.png",
				"assets/icon.png",
				"node_modules/dependency/src/index.js",
				"node_modules/dependency/build/Release/native.node",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := filter(tt.files, newVscodeignoreFilter(tt.vscodeignore)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q\nwant %q", got, tt.want)
			}
		})
	}
}

// The expected answers are minimatch 10.2.6's with { dot: true }.
func TestMinimatch(t *testing.T) {
	tests := []struct {
		path, pattern string
		want          bool
	}{
		{"a", "a/**", false},
		{"a/b", "a/**", true},
		{".x/y", "**", true},
		{"x/.y", "x/*", true},
		{"extension.js.map", "*.map", true},
		{"d/x.map", "*.map", false},
		{"a/b/c", "a/**/c", true},
		{"a/c", "a/**/c", true},
		{"x.ts", "*.{ts,js}", true},
		{"x.js", "*.{ts,js}", true},
		{"build/a.txt", "build/**", true},
		{"n/build/a", "build/**", false},
		{"tsconfig.json", "tsconfig*.json", true},
		{"src/tsconfig.json", "tsconfig*.json", false},
		{"a/b.tsbuildinfo", "**/*.tsbuildinfo", true},
	}
	for _, tt := range tests {
		t.Run(tt.pattern+" "+tt.path, func(t *testing.T) {
			if got := minimatch(tt.path, tt.pattern); got != tt.want {
				t.Errorf("minimatch(%q, %q) = %v, want %v", tt.path, tt.pattern, got, tt.want)
			}
		})
	}
}

// TestListsMatchUpstream reads excludedExtensions and
// packagedDependenciesByExtension from upstream's build/lib/extensions.ts.
func TestListsMatchUpstream(t *testing.T) {
	src := upstream.RequireSource(t)
	data, err := os.ReadFile(filepath.Join(src, "build", "lib", "extensions.ts"))
	if err != nil {
		t.Fatal(err)
	}
	body := func(start string) string {
		t.Helper()
		_, rest, ok := strings.Cut(string(data), start)
		if !ok {
			t.Fatalf("extensions.ts has no %q", start)
		}
		block, _, ok := strings.Cut(rest, "};")
		if !ok {
			block, _, _ = strings.Cut(rest, "];")
		}
		return block
	}
	quoted := regexp.MustCompile(`'([^']+)'`)
	var excluded []string
	for _, m := range quoted.FindAllStringSubmatch(strings.SplitN(body("const excludedExtensions = ["), "]", 2)[0], -1) {
		excluded = append(excluded, m[1])
	}
	if !reflect.DeepEqual(excluded, excludedExtensions) {
		t.Errorf("excludedExtensions = %q, upstream has %q", excludedExtensions, excluded)
	}
	packaged := map[string][]string{}
	for _, line := range strings.Split(body("const packagedDependenciesByExtension: Record<string, string[]> = {"), "\n") {
		names := quoted.FindAllStringSubmatch(line, -1)
		if len(names) < 2 || names[0][1] == "copilot" { // copilot is excluded from the product
			continue
		}
		for _, n := range names[1:] {
			packaged[names[0][1]] = append(packaged[names[0][1]], n[1])
		}
	}
	if !reflect.DeepEqual(packaged, packagedDependencies) {
		t.Errorf("packagedDependencies = %q, upstream has %q", packagedDependencies, packaged)
	}
}
