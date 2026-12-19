// Package jsjson parses JSON into values that keep their key order and writes
// them back as JavaScript's JSON.stringify does, so a Go build step can do
// what upstream's build does with JSON.parse and JSON.stringify
// (build/lib/extensions.ts updateExtensionPackageJSON and
// minifyExtensionResources) and give the same bytes.
package jsjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vinaycharlie01/gocode/internal/base/jsonc"
)

// Object is a JSON object in key order. A key given twice keeps its first
// position and its last value, as JSON.parse does.
type Object struct {
	keys   []string
	values map[string]any
}

// Keys returns the keys in order.
func (o *Object) Keys() []string { return o.keys }

// Get returns the value of key.
func (o *Object) Get(key string) (any, bool) {
	v, ok := o.values[key]
	return v, ok
}

// Set sets key, at the end when it is new.
func (o *Object) Set(key string, v any) {
	if o.values == nil {
		o.values = map[string]any{}
	}
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = v
}

// Delete removes key, as the delete operator does.
func (o *Object) Delete(key string) {
	if _, ok := o.values[key]; !ok {
		return
	}
	delete(o.values, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			return
		}
	}
}

// ErrSyntax marks input that JSON.parse refuses.
var ErrSyntax = errors.New("jsjson: invalid JSON")

// Parse reads strict JSON. Values are *Object, []any, string, json.Number,
// bool and nil.
func Parse(data []byte) (any, error) {
	if !json.Valid(data) {
		return nil, ErrSyntax
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := value(dec)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// ParseJSONC reads JSON with comments and trailing commas, as jsonc-parser's
// parse with allowTrailingComma does when it reports no error.
func ParseJSONC(data []byte) (any, error) {
	return Parse(jsonc.Standardize(data))
}

func value(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSyntax, err)
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := &Object{values: map[string]any{}}
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return nil, fmt.Errorf("%w: %w", ErrSyntax, err)
				}
				v, err := value(dec)
				if err != nil {
					return nil, err
				}
				o.Set(k.(string), v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, fmt.Errorf("%w: %w", ErrSyntax, err)
			}
			return o, nil
		case '[':
			a := []any{}
			for dec.More() {
				v, err := value(dec)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, fmt.Errorf("%w: %w", ErrSyntax, err)
			}
			return a, nil
		}
	default:
		return t, nil
	}
	return nil, fmt.Errorf("%w: unexpected %v", ErrSyntax, tok)
}

// Stringify writes v as JSON.stringify(v) does, without indentation.
func Stringify(v any) ([]byte, error) {
	var b bytes.Buffer
	if err := write(&b, v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func write(w *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case nil:
		w.WriteString("null")
	case bool:
		w.WriteString(strconv.FormatBool(t))
	case string:
		writeString(w, t)
	case json.Number:
		f, err := strconv.ParseFloat(string(t), 64)
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			return fmt.Errorf("jsjson: number %q: %w", t, err)
		}
		w.WriteString(FormatNumber(f))
	case float64:
		w.WriteString(FormatNumber(t))
	case []any:
		w.WriteByte('[')
		for i, e := range t {
			if i > 0 {
				w.WriteByte(',')
			}
			if err := write(w, e); err != nil {
				return err
			}
		}
		w.WriteByte(']')
	case *Object:
		w.WriteByte('{')
		for i, k := range t.keys {
			if i > 0 {
				w.WriteByte(',')
			}
			writeString(w, k)
			w.WriteByte(':')
			if err := write(w, t.values[k]); err != nil {
				return err
			}
		}
		w.WriteByte('}')
	default:
		return fmt.Errorf("jsjson: cannot stringify %T", v)
	}
	return nil
}

// FormatNumber is ECMAScript's Number::toString for a finite number, which
// JSON.stringify uses; a non-finite number becomes null.
func FormatNumber(f float64) string {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "null"
	}
	if f == 0 {
		return "0" // -0 too
	}
	sign := ""
	if f < 0 {
		sign, f = "-", -f
	}
	// Shortest round-tripping digits d1..dk and exponent: f = 0.d1..dk * 10^n.
	e := strconv.FormatFloat(f, 'e', -1, 64)
	mant, exp, _ := strings.Cut(e, "e")
	digits := strings.Replace(mant, ".", "", 1)
	x, _ := strconv.Atoi(exp)
	k, n := len(digits), x+1
	var s string
	switch {
	case k <= n && n <= 21:
		s = digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		s = digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		s = "0." + strings.Repeat("0", -n) + digits
	default:
		s = digits[:1]
		if k > 1 {
			s += "." + digits[1:]
		}
		ex := n - 1
		if ex >= 0 {
			s += "e+" + strconv.Itoa(ex)
		} else {
			s += "e-" + strconv.Itoa(-ex)
		}
	}
	return sign + s
}

// writeString quotes s as JSON.stringify does: ", \ and the control
// characters escaped, \b \f \n \r \t by name, everything else as is.
func writeString(w *bytes.Buffer, s string) {
	w.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			w.WriteString(`\"`)
		case '\\':
			w.WriteString(`\\`)
		case '\b':
			w.WriteString(`\b`)
		case '\f':
			w.WriteString(`\f`)
		case '\n':
			w.WriteString(`\n`)
		case '\r':
			w.WriteString(`\r`)
		case '\t':
			w.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(w, `\u%04x`, r)
			} else {
				var buf [utf8.UTFMax]byte
				w.Write(buf[:utf8.EncodeRune(buf[:], r)])
			}
		}
	}
	w.WriteByte('"')
}
