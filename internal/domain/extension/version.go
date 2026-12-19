// Package extension holds the rules for an extension's manifest: version
// ranges in engines.vscode, manifest validation, %key% translation,
// implicit activation events and the description the extension host
// receives.
//
// Upstream: src/vs/platform/extensions/common/extensionValidator.ts,
// src/vs/platform/extensionManagement/common/extensionNls.ts,
// src/vs/platform/extensionManagement/common/implicitActivationEvents.ts and
// the generators of each contribution point, and toExtensionDescription in
// src/vs/platform/extensionManagement/common/extensionsScannerService.ts, at
// 1.151.0. The tests read upstream's own test files.
package extension

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ParsedVersion is extensionValidator.ts IParsedVersion.
type ParsedVersion struct {
	HasCaret, HasGreaterEquals bool
	MajorBase                  int
	MajorMustEqual             bool
	MinorBase                  int
	MinorMustEqual             bool
	PatchBase                  int
	PatchMustEqual             bool
	PreRelease                 string // "" for none (upstream: null)
}

// NormalizedVersion is extensionValidator.ts INormalizedVersion.
type NormalizedVersion struct {
	MajorBase      int
	MajorMustEqual bool
	MinorBase      int
	MinorMustEqual bool
	PatchBase      int
	PatchMustEqual bool
	NotBefore      int64 // milliseconds since the epoch, or 0
	IsMinimum      bool
}

var (
	versionRegexp   = regexp.MustCompile(`^(\^|>=)?((\d+)|x)\.((\d+)|x)\.((\d+)|x)(\-.*)?$`)
	notBeforeRegexp = regexp.MustCompile(`^-(\d{4})(\d{2})(\d{2})(\d{2})?(\d{2})?$`)
)

// IsValidVersionStr is extensionValidator.ts isValidVersionStr.
func IsValidVersionStr(version string) bool {
	version = strings.TrimSpace(version)
	return version == "*" || versionRegexp.MatchString(version)
}

// ParseVersion is extensionValidator.ts parseVersion; ok is false where
// upstream returns null.
func ParseVersion(version string) (ParsedVersion, bool) {
	if !IsValidVersionStr(version) {
		return ParsedVersion{}, false
	}
	version = strings.TrimSpace(version)
	if version == "*" {
		return ParsedVersion{}, true
	}
	m := versionRegexp.FindStringSubmatch(version)
	if m == nil {
		return ParsedVersion{}, false
	}
	part := func(s string) (int, bool) {
		if s == "x" {
			return 0, false
		}
		n, _ := strconv.Atoi(s) // the regexp allows only digits
		return n, true
	}
	var p ParsedVersion
	p.HasCaret = m[1] == "^"
	p.HasGreaterEquals = m[1] == ">="
	p.MajorBase, p.MajorMustEqual = part(m[2])
	p.MinorBase, p.MinorMustEqual = part(m[4])
	p.PatchBase, p.PatchMustEqual = part(m[6])
	p.PreRelease = m[8]
	return p, true
}

// NormalizeVersion is extensionValidator.ts normalizeVersion.
func NormalizeVersion(v ParsedVersion) NormalizedVersion {
	n := NormalizedVersion{
		MajorBase: v.MajorBase, MajorMustEqual: v.MajorMustEqual,
		MinorBase: v.MinorBase, MinorMustEqual: v.MinorMustEqual,
		PatchBase: v.PatchBase, PatchMustEqual: v.PatchMustEqual,
		IsMinimum: v.HasGreaterEquals,
	}
	if v.HasCaret {
		if v.MajorBase == 0 {
			n.PatchMustEqual = false
		} else {
			n.MinorMustEqual = false
			n.PatchMustEqual = false
		}
	}
	if v.PreRelease != "" {
		if m := notBeforeRegexp.FindStringSubmatch(v.PreRelease); m != nil {
			num := func(s string) int { n, _ := strconv.Atoi(s); return n }
			n.NotBefore = time.Date(num(m[1]), time.Month(num(m[2])), num(m[3]), num(m[4]), num(m[5]), 0, 0, time.UTC).UnixMilli()
		}
	}
	return n
}

func normalize(s string) (NormalizedVersion, bool) {
	p, ok := ParseVersion(s)
	if !ok {
		return NormalizedVersion{}, false
	}
	return NormalizeVersion(p), true
}

// productTimestamp is upstream's `new Date(date).getTime()`: 0 when the date
// is empty or does not parse (NaN is falsy there).
func productTimestamp(date string) int64 {
	if date == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02"} {
		if t, err := time.Parse(layout, date); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

// IsValidVersion is extensionValidator.ts isValidVersion: does the product
// version satisfy the desired range? productDate is an ISO date or "".
func IsValidVersion(productVersion, productDate, desired string) bool {
	version, ok := normalize(productVersion)
	if !ok {
		return false
	}
	want, ok := normalize(desired)
	if !ok {
		return false
	}
	return isValidNormalized(version, productTimestamp(productDate), want)
}

func isValidNormalized(version NormalizedVersion, productTs int64, want NormalizedVersion) bool {
	major, minor, patch := version.MajorBase, version.MinorBase, version.PatchBase
	dMajor, dMinor, dPatch := want.MajorBase, want.MinorBase, want.PatchBase
	majorEq, minorEq, patchEq := want.MajorMustEqual, want.MinorMustEqual, want.PatchMustEqual

	if want.IsMinimum {
		switch {
		case major > dMajor:
			return true
		case major < dMajor:
			return false
		case minor > dMinor:
			return true
		case minor < dMinor:
			return false
		case productTs != 0 && productTs < want.NotBefore:
			return false
		}
		return patch >= dPatch
	}
	// Anything < 1.0.0 is compatible with >= 1.0.0, except exact matches.
	if major == 1 && dMajor == 0 && (!majorEq || !minorEq || !patchEq) {
		dMajor, dMinor, dPatch = 1, 0, 0
		majorEq, minorEq, patchEq = true, false, false
	}
	switch {
	case major < dMajor:
		return false
	case major > dMajor:
		return !majorEq
	case minor < dMinor:
		return false
	case minor > dMinor:
		return !minorEq
	case patch < dPatch:
		return false
	case patch > dPatch:
		return !patchEq
	case productTs != 0 && productTs < want.NotBefore:
		return false
	}
	return true
}

// isVersionValid is extensionValidator.ts isVersionValid; notices get the
// reason when it returns false.
func isVersionValid(current, date, requested string, notices *[]string) bool {
	want, ok := normalize(requested)
	if !ok {
		*notices = append(*notices, "Could not parse `engines.vscode` value "+requested+". Please use, for example: ^1.22.0, ^1.22.x, etc.")
		return false
	}
	if want.MajorBase == 0 {
		if !want.MajorMustEqual || !want.MinorMustEqual {
			*notices = append(*notices, "Version specified in `engines.vscode` ("+requested+") is not specific enough. For vscode versions before 1.0.0, please define at a minimum the major and minor desired version. E.g. ^0.10.0, 0.10.x, 0.11.0, etc.")
			return false
		}
	} else if !want.MajorMustEqual {
		*notices = append(*notices, "Version specified in `engines.vscode` ("+requested+") is not specific enough. For vscode versions after 1.0.0, please define at a minimum the major desired version. E.g. ^1.10.0, 1.10.x, 1.x.x, 2.x.x, etc.")
		return false
	}
	version, ok := normalize(current)
	if !ok || !isValidNormalized(version, productTimestamp(date), want) {
		*notices = append(*notices, "Extension is not compatible with Code "+current+". Extension requires: "+requested+".")
		return false
	}
	return true
}

// IsEngineValid is extensionValidator.ts isEngineValid.
func IsEngineValid(engine, version, date string) bool {
	var notices []string
	return engine == "*" || isVersionValid(version, date, engine, &notices)
}
