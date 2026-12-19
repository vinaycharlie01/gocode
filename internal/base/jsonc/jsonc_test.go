package jsonc

import (
	"reflect"
	"testing"
)

// Inputs modeled on src/vs/base/test/common/json.test.ts "parse: objects with
// comments" and "parse: trailing comma".
func TestUnmarshal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want any
	}{
		{name: "line comment", in: "// comment\n{\"foo\": \"bar\"}", want: map[string]any{"foo": "bar"}},
		{name: "block comment", in: "/* g\n */ { \"foo\": //f\n\"bar\" }", want: map[string]any{"foo": "bar"}},
		{name: "trailing comma object", in: `{ "hello": [], }`, want: map[string]any{"hello": []any{}}},
		{name: "trailing comma array", in: `[ 1, 2, ]`, want: []any{1.0, 2.0}},
		{name: "trailing comma before comment", in: "{ \"a\": 1, // x\n }", want: map[string]any{"a": 1.0}},
		{name: "slashes inside strings", in: `{ "url": "http://x/*y*/" }`, want: map[string]any{"url": "http://x/*y*/"}},
		{name: "escaped quote", in: `{ "q": "a\"//b", }`, want: map[string]any{"q": `a"//b`}},
		{name: "comma inside string", in: `[ ",]" ]`, want: []any{",]"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got any
			if err := Unmarshal([]byte(tt.in), &got); err != nil {
				t.Fatalf("Unmarshal(%q): %v", tt.in, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Unmarshal(%q) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}

func TestUnmarshal_syntaxError(t *testing.T) {
	t.Parallel()
	var got any
	if err := Unmarshal([]byte(`{ "a": }`), &got); err == nil {
		t.Fatal("Unmarshal of a missing value succeeded")
	}
}
