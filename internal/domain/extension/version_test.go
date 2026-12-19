package extension

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vinaycharlie01/gocode/internal/upstream"
)

// upstreamValidatorTests returns the bodies of the test(...) blocks of
// upstream's extensionValidator.test.ts by name.
func upstreamValidatorTests(t *testing.T) map[string]string {
	t.Helper()
	src := upstream.RequireSource(t)
	data, err := os.ReadFile(filepath.Join(src, "src/vs/platform/extensions/test/common/extensionValidator.test.ts"))
	if err != nil {
		t.Fatal(err)
	}
	blocks := map[string]string{}
	parts := regexp.MustCompile(`\n\ttest\('([^']+)'`).Split(string(data), -1)
	names := regexp.MustCompile(`\n\ttest\('([^']+)'`).FindAllStringSubmatch(string(data), -1)
	for i, n := range names {
		blocks[n[1]] = parts[i+1]
	}
	return blocks
}

// calls returns the argument lists of every call of fn in body, split at
// top-level commas.
func calls(t *testing.T, body, fn string) [][]string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(fn) + `\((.*)\);`)
	var out [][]string
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		out = append(out, splitArgs(m[1]))
	}
	if len(out) == 0 {
		t.Fatalf("no %s calls found in upstream's test", fn)
	}
	return out
}

func splitArgs(s string) []string {
	var out []string
	depth, start := 0, 0
	quoted := false
	for i, c := range s {
		switch {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ',' && depth == 0:
			out = append(out, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	return append(out, strings.TrimSpace(s[start:]))
}

func str(t *testing.T, a string) string {
	t.Helper()
	if a == "null" {
		return ""
	}
	if len(a) < 2 || a[0] != '\'' || a[len(a)-1] != '\'' {
		t.Fatalf("not a string literal: %s", a)
	}
	return a[1 : len(a)-1]
}

func boolean(t *testing.T, a string) bool {
	t.Helper()
	b, err := strconv.ParseBool(a)
	if err != nil {
		t.Fatalf("not a boolean: %s", a)
	}
	return b
}

func num(t *testing.T, a string) int {
	t.Helper()
	n, err := strconv.Atoi(a)
	if err != nil {
		t.Fatalf("not a number: %s", a)
	}
	return n
}

// millis evaluates `new Date('...').getTime()` or a number literal.
func millis(t *testing.T, a string) int64 {
	t.Helper()
	if m := regexp.MustCompile(`^new Date\('([^']+)'\)\.getTime\(\)$`).FindStringSubmatch(a); m != nil {
		d, err := time.Parse(time.RFC3339, m[1])
		if err != nil {
			t.Fatal(err)
		}
		return d.UnixMilli()
	}
	return int64(num(t, a))
}

const upstreamProductVersion = "2021-05-11T21:54:30.577Z" // the test's productVersion, a date

func TestIsValidVersionStrUpstream(t *testing.T) {
	re := regexp.MustCompile(`isValidVersionStr\('([^']*)'\), (true|false)\)`)
	body := upstreamValidatorTests(t)["isValidVersionStr"]
	ms := re.FindAllStringSubmatch(body, -1)
	if len(ms) == 0 {
		t.Fatal("no cases")
	}
	for _, m := range ms {
		if got := IsValidVersionStr(m[1]); got != (m[2] == "true") {
			t.Errorf("IsValidVersionStr(%q) = %v, upstream %s", m[1], got, m[2])
		}
	}
}

func TestParseVersionUpstream(t *testing.T) {
	for _, a := range calls(t, upstreamValidatorTests(t)["parseVersion"], "assertParseVersion") {
		want := ParsedVersion{
			HasCaret: boolean(t, a[1]), HasGreaterEquals: boolean(t, a[2]),
			MajorBase: num(t, a[3]), MajorMustEqual: boolean(t, a[4]),
			MinorBase: num(t, a[5]), MinorMustEqual: boolean(t, a[6]),
			PatchBase: num(t, a[7]), PatchMustEqual: boolean(t, a[8]),
			PreRelease: str(t, a[9]),
		}
		got, ok := ParseVersion(str(t, a[0]))
		if !ok || got != want {
			t.Errorf("ParseVersion(%s) = %+v, %v; upstream %+v", a[0], got, ok, want)
		}
	}
}

func TestNormalizeVersionUpstream(t *testing.T) {
	for _, a := range calls(t, upstreamValidatorTests(t)["normalizeVersion"], "assertNormalizeVersion") {
		want := NormalizedVersion{
			MajorBase: num(t, a[1]), MajorMustEqual: boolean(t, a[2]),
			MinorBase: num(t, a[3]), MinorMustEqual: boolean(t, a[4]),
			PatchBase: num(t, a[5]), PatchMustEqual: boolean(t, a[6]),
			IsMinimum: boolean(t, a[7]),
		}
		if len(a) > 8 {
			want.NotBefore = millis(t, a[8])
		}
		p, ok := ParseVersion(str(t, a[0]))
		if got := NormalizeVersion(p); !ok || got != want {
			t.Errorf("NormalizeVersion(%s) = %+v; upstream %+v", a[0], got, want)
		}
	}
}

func TestIsValidVersionUpstream(t *testing.T) {
	for _, a := range calls(t, upstreamValidatorTests(t)["isValidVersion"], "testIsValidVersion") {
		if got, want := IsValidVersion(str(t, a[0]), upstreamProductVersion, str(t, a[1])), boolean(t, a[2]); got != want {
			t.Errorf("IsValidVersion(%s, %s) = %v, upstream %v", a[0], a[1], got, want)
		}
	}
}

func TestIsValidExtensionVersionUpstream(t *testing.T) {
	body := upstreamValidatorTests(t)["isValidExtensionVersion"]
	check := func(version, desired string, builtin, hasMain, want bool) {
		t.Helper()
		m := Manifest{"name": "test", "publisher": "test", "version": "0.0.0", "engines": map[string]any{"vscode": desired}}
		if hasMain {
			m["main"] = "something"
		}
		var notices []string
		if got := IsValidExtensionVersion(version, upstreamProductVersion, m, builtin, &notices); got != want {
			t.Errorf("IsValidExtensionVersion(%q, %q, builtin %v, main %v) = %v, upstream %v (%v)", version, desired, builtin, hasMain, got, want, notices)
		}
	}
	n := 0
	for _, fn := range []string{"testIsValidExtensionVersion", "testIsInvalidExtensionVersion", "testIsValidVersion"} {
		for _, a := range calls(t, body, fn) {
			n++
			switch fn {
			case "testIsValidVersion":
				check(str(t, a[0]), str(t, a[1]), false, true, boolean(t, a[2]))
			default:
				check(str(t, a[0]), str(t, a[1]), boolean(t, a[2]), boolean(t, a[3]), fn == "testIsValidExtensionVersion")
			}
		}
	}
	t.Logf("%d upstream cases", n)
	t.Run("browser only", func(t *testing.T) {
		// 'isValidExtensionVersion checks browser only extensions'
		m := Manifest{"name": "test", "publisher": "test", "version": "0.0.0", "engines": map[string]any{"vscode": "^1.45.0"}, "browser": "something"}
		var notices []string
		if IsValidExtensionVersion("1.44.0", "", m, false, &notices) {
			t.Error("1.44.0 accepted ^1.45.0")
		}
	})
}

// TestSemverValid holds node-semver 5.5.0's answers, from running upstream's
// src/vs/base/common/semver/semver.js under Node.
func TestSemverValid(t *testing.T) {
	cases := map[string]bool{
		"1.0.0": true, "v1.0.0": true, " 1.0.0": false, "=1.0.0": false,
		"1.0.0-rc.1+b.2": true, "1.0": false, "01.0.0": false, "1.0.0-01": false,
		"1.0.0-0a": true, "1.0.0-": false, "9007199254740992.0.0": false, "1.0.0+": false,
	}
	for v, want := range cases {
		if got := SemverValid(v); got != want {
			t.Errorf("SemverValid(%q) = %v, node-semver %v", v, got, want)
		}
	}
}
