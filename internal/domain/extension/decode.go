package extension

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// decodeManifest parses strict JSON (JSON.parse, as scanExtensionManifest
// uses) into the values encoding/json gives with UseNumber, and records the
// key order of contributes and contributes.views in the same pass. Before
// it, ParseManifest and ParseKeyOrder read a manifest four times over;
// BenchmarkScanSystem has the numbers in port/notes.md.
//
// A repeated key keeps the last value, as JSON.parse and encoding/json do,
// and its first position.
func decodeManifest(data []byte) (map[string]any, KeyOrder, error) {
	d := decoder{data: data}
	d.space()
	v, err := d.value(0, pathTop)
	if err != nil {
		return nil, KeyOrder{}, err
	}
	d.space()
	if d.pos != len(d.data) {
		return nil, KeyOrder{}, d.errorf("invalid character after top-level value")
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, KeyOrder{}, ErrNotObject
	}
	return m, d.order, nil
}

// errSyntax is a manifest that is not JSON.
var errSyntax = errors.New("invalid JSON")

type pathKind int

const (
	pathOther       pathKind = iota
	pathTop                  // the manifest object
	pathContributes          // manifest.contributes
	pathViews                // manifest.contributes.views
)

// maxDepth bounds nesting so a hostile manifest cannot exhaust the stack;
// encoding/json allows 10000.
const maxDepth = 10000

type decoder struct {
	data  []byte
	pos   int
	order KeyOrder
}

func (d *decoder) errorf(format string, args ...any) error {
	return fmt.Errorf("%w at offset %d: %s", errSyntax, d.pos, fmt.Sprintf(format, args...))
}

func (d *decoder) space() {
	for d.pos < len(d.data) {
		switch d.data[d.pos] {
		case ' ', '\t', '\n', '\r':
			d.pos++
		default:
			return
		}
	}
}

func (d *decoder) value(depth int, kind pathKind) (any, error) {
	if depth > maxDepth {
		return nil, d.errorf("exceeded max depth")
	}
	if d.pos >= len(d.data) {
		return nil, d.errorf("unexpected end of JSON input")
	}
	switch c := d.data[d.pos]; {
	case c == '{':
		return d.object(depth, kind)
	case c == '[':
		return d.array(depth)
	case c == '"':
		return d.string()
	case c == '-' || (c >= '0' && c <= '9'):
		return d.number()
	case d.literal("true"):
		return true, nil
	case d.literal("false"):
		return false, nil
	case d.literal("null"):
		return nil, nil
	}
	return nil, d.errorf("invalid character %q looking for beginning of value", d.data[d.pos])
}

func (d *decoder) literal(word string) bool {
	if len(d.data)-d.pos >= len(word) && string(d.data[d.pos:d.pos+len(word)]) == word {
		d.pos += len(word)
		return true
	}
	return false
}

func (d *decoder) object(depth int, kind pathKind) (map[string]any, error) {
	d.pos++ // {
	m := map[string]any{}
	var keys *[]string
	switch kind {
	case pathContributes:
		keys = &d.order.Contributes
	case pathViews:
		keys = &d.order.Views
	}
	d.space()
	if d.pos < len(d.data) && d.data[d.pos] == '}' {
		d.pos++
		return m, nil
	}
	for {
		d.space()
		if d.pos >= len(d.data) || d.data[d.pos] != '"' {
			return nil, d.errorf("expected string for object key")
		}
		k, err := d.string()
		if err != nil {
			return nil, err
		}
		d.space()
		if d.pos >= len(d.data) || d.data[d.pos] != ':' {
			return nil, d.errorf("expected ':' after object key")
		}
		d.pos++
		d.space()
		child := pathOther
		switch {
		case kind == pathTop && k == "contributes":
			child = pathContributes
		case kind == pathContributes && k == "views":
			child = pathViews
		}
		v, err := d.value(depth+1, child)
		if err != nil {
			return nil, err
		}
		if _, seen := m[k]; !seen && keys != nil {
			*keys = append(*keys, k)
		}
		m[k] = v
		d.space()
		if d.pos >= len(d.data) {
			return nil, d.errorf("unexpected end of JSON input")
		}
		switch d.data[d.pos] {
		case ',':
			d.pos++
		case '}':
			d.pos++
			return m, nil
		default:
			return nil, d.errorf("expected ',' or '}' after object value")
		}
	}
}

func (d *decoder) array(depth int) ([]any, error) {
	d.pos++ // [
	out := []any{}
	d.space()
	if d.pos < len(d.data) && d.data[d.pos] == ']' {
		d.pos++
		return out, nil
	}
	for {
		d.space()
		v, err := d.value(depth+1, pathOther)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		d.space()
		if d.pos >= len(d.data) {
			return nil, d.errorf("unexpected end of JSON input")
		}
		switch d.data[d.pos] {
		case ',':
			d.pos++
		case ']':
			d.pos++
			return out, nil
		default:
			return nil, d.errorf("expected ',' or ']' after array element")
		}
	}
}

// number scans a JSON number and returns it as json.Number.
func (d *decoder) number() (json.Number, error) {
	start := d.pos
	if d.data[d.pos] == '-' {
		d.pos++
	}
	digits := func() int {
		n := 0
		for d.pos < len(d.data) && d.data[d.pos] >= '0' && d.data[d.pos] <= '9' {
			d.pos++
			n++
		}
		return n
	}
	if d.pos < len(d.data) && d.data[d.pos] == '0' {
		d.pos++
	} else if digits() == 0 {
		return "", d.errorf("invalid number")
	}
	if d.pos < len(d.data) && d.data[d.pos] == '.' {
		d.pos++
		if digits() == 0 {
			return "", d.errorf("invalid number")
		}
	}
	if d.pos < len(d.data) && (d.data[d.pos] == 'e' || d.data[d.pos] == 'E') {
		d.pos++
		if d.pos < len(d.data) && (d.data[d.pos] == '+' || d.data[d.pos] == '-') {
			d.pos++
		}
		if digits() == 0 {
			return "", d.errorf("invalid number")
		}
	}
	return json.Number(d.data[start:d.pos]), nil
}

// string scans a JSON string. The common case, no escapes and valid UTF-8,
// is one slice conversion.
func (d *decoder) string() (string, error) {
	d.pos++ // "
	start := d.pos
	for d.pos < len(d.data) {
		c := d.data[d.pos]
		switch {
		case c == '"':
			s := d.data[start:d.pos]
			d.pos++
			if !utf8.Valid(s) {
				return string([]rune(string(s))), nil // invalid bytes become U+FFFD, as encoding/json
			}
			return string(s), nil
		case c == '\\':
			return d.escapedString(start)
		case c < 0x20:
			return "", d.errorf("invalid character in string literal")
		}
		d.pos++
	}
	return "", d.errorf("unexpected end of JSON input")
}

func (d *decoder) escapedString(start int) (string, error) {
	buf := make([]byte, 0, d.pos-start+16)
	buf = append(buf, d.data[start:d.pos]...)
	for d.pos < len(d.data) {
		c := d.data[d.pos]
		switch {
		case c == '"':
			d.pos++
			if !utf8.Valid(buf) {
				return string([]rune(string(buf))), nil
			}
			return string(buf), nil
		case c < 0x20:
			return "", d.errorf("invalid character in string literal")
		case c != '\\':
			buf = append(buf, c)
			d.pos++
			continue
		}
		d.pos++ // backslash
		if d.pos >= len(d.data) {
			break
		}
		e := d.data[d.pos]
		d.pos++
		switch e {
		case '"', '\\', '/':
			buf = append(buf, e)
		case 'b':
			buf = append(buf, '\b')
		case 'f':
			buf = append(buf, '\f')
		case 'n':
			buf = append(buf, '\n')
		case 'r':
			buf = append(buf, '\r')
		case 't':
			buf = append(buf, '\t')
		case 'u':
			r, ok := d.hex4()
			if !ok {
				return "", d.errorf("invalid \\u escape")
			}
			if utf16.IsSurrogate(r) {
				// A high surrogate followed by \u low surrogate is one rune;
				// a lone surrogate is U+FFFD, as encoding/json.
				save := d.pos
				if d.pos+1 < len(d.data) && d.data[d.pos] == '\\' && d.data[d.pos+1] == 'u' {
					d.pos += 2
					if r2, ok := d.hex4(); ok {
						if dec := utf16.DecodeRune(r, r2); dec != utf8.RuneError {
							buf = utf8.AppendRune(buf, dec)
							continue
						}
					}
				}
				d.pos = save
				r = utf8.RuneError
			}
			buf = utf8.AppendRune(buf, r)
		default:
			return "", d.errorf("invalid escape character %q", e)
		}
	}
	return "", d.errorf("unexpected end of JSON input")
}

func (d *decoder) hex4() (rune, bool) {
	if len(d.data)-d.pos < 4 {
		return 0, false
	}
	n, err := strconv.ParseUint(string(d.data[d.pos:d.pos+4]), 16, 32)
	if err != nil {
		return 0, false
	}
	d.pos += 4
	return rune(n), true
}
