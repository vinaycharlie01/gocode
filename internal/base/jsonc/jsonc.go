// Package jsonc reads JSON with comments and trailing commas, the dialect of
// VS Code's settings, themes and package.json files.
//
// Upstream: src/vs/base/common/json.ts parse with allowTrailingComma. This
// port strips line and block comments and trailing commas outside strings and
// hands the result to encoding/json, so unlike upstream a syntax error fails
// the whole parse instead of yielding a partial value (port/ledger units
// base/common).
package jsonc

import (
	"encoding/json"
	"fmt"
)

// Standardize returns src with comments and trailing commas removed. Removed
// comment bytes become spaces and newlines are kept, so offsets and line
// numbers in encoding/json errors match the original text.
func Standardize(src []byte) []byte {
	out := make([]byte, len(src))
	copy(out, src)
	const (
		code = iota
		str
		line
		block
	)
	state := code
	lastComma := -1
	for i := 0; i < len(out); i++ {
		c := out[i]
		switch state {
		case str:
			if c == '\\' {
				i++
			} else if c == '"' {
				state = code
			}
		case line:
			if c == '\n' || c == '\r' {
				state = code
			} else {
				out[i] = ' '
			}
		case block:
			if c == '*' && i+1 < len(out) && out[i+1] == '/' {
				out[i], out[i+1] = ' ', ' '
				i++
				state = code
			} else if c != '\n' && c != '\r' {
				out[i] = ' '
			}
		default:
			switch {
			case c == '"':
				state = str
				lastComma = -1
			case c == '/' && i+1 < len(out) && out[i+1] == '/':
				out[i], out[i+1] = ' ', ' '
				i++
				state = line
			case c == '/' && i+1 < len(out) && out[i+1] == '*':
				out[i], out[i+1] = ' ', ' '
				i++
				state = block
			case c == ',':
				lastComma = i
			case c == '}' || c == ']':
				if lastComma >= 0 {
					out[lastComma] = ' '
				}
				lastComma = -1
			case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			default:
				lastComma = -1
			}
		}
	}
	return out
}

// Unmarshal parses JSON with comments and trailing commas into v.
func Unmarshal(src []byte, v any) error {
	if err := json.Unmarshal(Standardize(src), v); err != nil {
		return fmt.Errorf("parse jsonc: %w", err)
	}
	return nil
}
