package jsjson

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/vinaycharlie01/gocode/internal/upstream"
)

// The expected strings are JSON.stringify(JSON.parse(in)) under Node 22.
func TestRoundTrip(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"zero", "0", "0"},
		{"negative zero", "-0", "0"},
		{"integer float", "1.0", "1"},
		{"exponent switch", "1e21", "1e+21"},
		{"below the switch", "1e20", "100000000000000000000"},
		{"rounded integer", "123456789012345678901", "123456789012345680000"},
		{"small fixed", "0.000001", "0.000001"},
		{"small exponent", "0.0000001", "1e-7"},
		{"small fraction exponent", "1.5e-7", "1.5e-7"},
		{"negative", "-2.5", "-2.5"},
		{"large", "1e300", "1e+300"},
		{"capital E", "1E3", "1000"},
		{"tiny", "123e-20", "1.23e-18"},
		{"above 2^53", "9007199254740993", "9007199254740992"},
		{"string escapes", `"a\"b\\c\b\f\n\r\t\u0001\u007f\u2028é😀"`, "\"a\\\"b\\\\c\\b\\f\\n\\r\\t\\u0001\u007f\u2028é😀\""},
		{"key order kept", `{"b":1,"a":{"d":[1,true,null],"c":"x"}}`, `{"b":1,"a":{"d":[1,true,null],"c":"x"}}`},
		{"duplicate key: first place, last value", `{"a":1,"b":2,"a":3}`, `{"a":3,"b":2}`},
		{"whitespace dropped", "{ \"a\" : [ 1 , 2 ] }\n", `{"a":[1,2]}`},
		{"empty", `{"a":{},"b":[]}`, `{"a":{},"b":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Stringify(v)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	for _, in := range []string{"", "{", `{"a":1,}`, "// c\n{}", "{} {}"} {
		if _, err := Parse([]byte(in)); !errors.Is(err, ErrSyntax) {
			t.Errorf("Parse(%q): err = %v, want ErrSyntax", in, err)
		}
	}
}

func TestParseJSONC(t *testing.T) {
	v, err := ParseJSONC([]byte("{\n // comment\n \"a\": [1, 2,], /* b */ \"b\": \"//not a comment\",\n}"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Stringify(v)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"a":[1,2],"b":"//not a comment"}`; string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestObjectEdits(t *testing.T) {
	v, err := Parse([]byte(`{"name":"git","scripts":{},"main":"./out/main","dependencies":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	o := v.(*Object)
	o.Delete("scripts")
	o.Delete("dependencies")
	o.Delete("absent")
	o.Set("main", "./dist/main")
	o.Set("added", true)
	got, err := Stringify(o)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"name":"git","main":"./dist/main","added":true}`; string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// TestUpstreamManifestsMatchNode runs JSON.stringify(JSON.parse(file)) under
// Node for every built-in extension manifest and compares the bytes.
func TestUpstreamManifestsMatchNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH")
	}
	src := upstream.RequireSource(t)
	files, err := filepath.Glob(filepath.Join(src, "extensions", "*", "package.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no upstream manifests: %v", err)
	}
	for _, f := range files {
		t.Run(filepath.Base(filepath.Dir(f)), func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			want, err := exec.Command(node, "-e", `process.stdout.write(JSON.stringify(JSON.parse(require("fs").readFileSync(process.argv[1], "utf8"))))`, f).Output()
			if err != nil {
				t.Fatal(err)
			}
			v, err := Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Stringify(v)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("differs from Node (%d vs %d bytes)", len(got), len(want))
			}
		})
	}
}
