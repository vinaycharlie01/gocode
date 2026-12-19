package extension

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Manifest is an extension's package.json as JSON values, kept whole: the
// extension host reads fields this package never names, so nothing is
// dropped. Numbers are json.Number so they pass through unchanged.
type Manifest map[string]any

// ParseManifest decodes a package.json, which must be a JSON object
// (extensionsScannerService.ts scanExtensionManifest), and the key order the
// activation events depend on (decode.go).
func ParseManifest(data []byte) (Manifest, KeyOrder, error) {
	m, order, err := decodeManifest(data)
	if err != nil {
		return nil, KeyOrder{}, fmt.Errorf("parse manifest: %w", err)
	}
	return Manifest(m), order, nil
}

// ErrNotObject is a manifest or message bundle that is not a JSON object.
var ErrNotObject = fmt.Errorf("not a JSON object")

// String returns a string field, or "" and false.
func (m Manifest) String(key string) (string, bool) {
	s, ok := m[key].(string)
	return s, ok
}

// Severity is a validation's severity (base/common/severity.ts).
type Severity int

const (
	SeverityWarning Severity = 2
	SeverityError   Severity = 3
)

// Validation is one finding of ValidateManifest.
type Validation struct {
	Severity Severity
	Message  string
}

// ValidateManifest is extensionValidator.ts validateExtensionManifest:
// extensionLocation is the extension folder's URI path.
func ValidateManifest(productVersion, productDate, extensionLocation string, m Manifest, builtin bool) []Validation {
	var out []Validation
	fail := func(msg string) []Validation { return append(out, Validation{SeverityError, msg}) }
	mandatory := func(prop, typ string) string {
		return fmt.Sprintf("property `%s` is mandatory and must be of type `%s`", prop, typ)
	}
	optionalArray := func(prop string) string {
		return fmt.Sprintf("property `%s` can be omitted or must be of type `string[]`", prop)
	}
	if v, ok := m["publisher"]; ok && !isString(v) {
		return fail("property publisher must be of type `string`.")
	}
	if !isString(m["name"]) {
		return fail(mandatory("name", "string"))
	}
	if !isString(m["version"]) {
		return fail(mandatory("version", "string"))
	}
	engines, _ := m["engines"].(map[string]any)
	if !truthy(m["engines"]) {
		return fail(mandatory("engines", "object"))
	}
	if !isString(engines["vscode"]) {
		return fail(mandatory("engines.vscode", "string"))
	}
	for _, prop := range []string{"extensionDependencies", "extensionAffinity"} {
		if v, ok := m[prop]; ok && !isStringArray(v) {
			return fail(optionalArray(prop))
		}
	}
	_, hasMain := m["main"]
	_, hasBrowser := m["browser"]
	if v, ok := m["activationEvents"]; ok {
		if !isStringArray(v) {
			return fail(optionalArray("activationEvents"))
		}
		if !hasMain && !hasBrowser {
			return fail("property `activationEvents` should be omitted if the extension doesn't have a `main` or `browser` property.")
		}
	}
	if _, ok := m["extensionKind"]; ok && !hasMain {
		out = append(out, Validation{SeverityWarning, "property `extensionKind` can be defined only if property `main` is also defined."})
	}
	for _, prop := range []string{"main", "browser"} {
		v, ok := m[prop]
		if !ok {
			continue
		}
		s, isStr := v.(string)
		if !isStr {
			return fail(fmt.Sprintf("property `%s` can be omitted or must be of type `string`", prop))
		}
		if loc := path.Join(extensionLocation, s); !isEqualOrParent(loc, extensionLocation) {
			out = append(out, Validation{SeverityWarning, fmt.Sprintf("Expected `%s` (%s) to be included inside extension's folder (%s). This might make the extension non-portable.", prop, loc, extensionLocation)})
		}
	}
	version, _ := m.String("version")
	if !SemverValid(version) {
		return fail("Extension version is not semver compatible.")
	}
	var notices []string
	if !IsValidExtensionVersion(productVersion, productDate, m, builtin, &notices) {
		for _, n := range notices {
			out = append(out, Validation{SeverityError, n})
		}
	}
	return out
}

// IsValidExtensionVersion is extensionValidator.ts isValidExtensionVersion.
func IsValidExtensionVersion(productVersion, productDate string, m Manifest, builtin bool, notices *[]string) bool {
	_, hasMain := m["main"]
	_, hasBrowser := m["browser"]
	if builtin || (!hasMain && !hasBrowser) {
		return true // no version check for built-in or declarative extensions
	}
	engines, _ := m["engines"].(map[string]any)
	requested, _ := engines["vscode"].(string)
	return isVersionValid(productVersion, productDate, requested, notices)
}

// HasErrors reports whether any validation is an error, which makes the
// extension invalid (extensionsScannerService.ts validate).
func HasErrors(vs []Validation) bool {
	for _, v := range vs {
		if v.Severity == SeverityError {
			return true
		}
	}
	return false
}

func isString(v any) bool { _, ok := v.(string); return ok }

func isStringArray(v any) bool {
	arr, ok := v.([]any)
	if !ok {
		return false
	}
	for _, e := range arr {
		if !isString(e) {
			return false
		}
	}
	return true
}

// truthy is JavaScript's truthiness for decoded JSON.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil, jsNull:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case json.Number:
		f, err := t.Float64()
		return err == nil && f != 0
	}
	return true
}

// isEqualOrParent is resources.ts isEqualOrParent for file URI paths.
func isEqualOrParent(p, parent string) bool {
	if p == parent {
		return true
	}
	return strings.HasPrefix(p, strings.TrimSuffix(parent, "/")+"/")
}

// semverFull is node-semver 5.5.0's FULL expression
// (src/vs/base/common/semver/semver.js), strict mode: an optional v, three
// numeric identifiers without leading zeros, an optional prerelease and an
// optional build.
var semverFull = regexp.MustCompile(`^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)` +
	`(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][a-zA-Z0-9-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][a-zA-Z0-9-]*))*))?` +
	`(?:\+([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$`)

// semverMaxLength is node-semver's MAX_LENGTH.
const semverMaxLength = 256

// maxSafeInteger is JavaScript's Number.MAX_SAFE_INTEGER, node-semver's bound.
const maxSafeInteger = 1<<53 - 1

// SemverValid is node-semver 5.5.0 valid(version) without loose mode: the
// string matches FULL and each number is at most Number.MAX_SAFE_INTEGER.
func SemverValid(version string) bool {
	if len(version) > semverMaxLength {
		return false
	}
	m := semverFull.FindStringSubmatch(version)
	if m == nil {
		return false
	}
	for _, n := range m[1:4] {
		v, err := strconv.ParseFloat(n, 64)
		if err != nil || v > maxSafeInteger {
			return false
		}
	}
	return true
}
