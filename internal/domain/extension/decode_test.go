package extension

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinaycharlie01/gocode/internal/upstream"
)

// stdlibManifest is the reference: encoding/json with UseNumber.
func stdlibManifest(data []byte) (map[string]any, error) {
	if !json.Valid(data) {
		return nil, errSyntax
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if v == nil {
		return nil, ErrNotObject // top-level null: getNodeType is not object
	}
	return v, nil
}

func FuzzDecodeManifest(f *testing.F) {
	for _, s := range []string{
		`{}`, `{"a":1,"a":2}`, `{"s":"\u00e9\ud83d\ude00\ud800x\/\"\\\b\f\n\r\t"}`, `{"n":[-0.5e+10,0,1E3,true,false,null]}`,
		`{"contributes":{"views":{"b":[],"a":[]},"commands":[]}}`, "{\"x\":\"\xff\"}", `{"a":01}`, `{"a":1,}`, `[1]`, `{"a":"\u12"}`, `null`, `{}}`,
	} {
		f.Add([]byte(s))
	}
	if src, err := upstream.Source(); err == nil {
		files, _ := filepath.Glob(filepath.Join(src, "extensions", "*", "package.json"))
		for _, file := range files {
			if b, err := os.ReadFile(file); err == nil {
				f.Add(b)
			}
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		got, _, err := decodeManifest(data)
		want, werr := stdlibManifest(data)
		if (err == nil) != (werr == nil) {
			// encoding/json rejects a non-object top level through the
			// map target; decodeManifest reports ErrNotObject.
			t.Fatalf("decodeManifest err %v, encoding/json err %v for %q", err, werr, data)
		}
		if err == nil && !reflect.DeepEqual(got, want) {
			t.Fatalf("decodeManifest\n got %#v\nwant %#v", got, want)
		}
	})
}

func TestDecodeManifestKeyOrder(t *testing.T) {
	_, order, err := decodeManifest([]byte(`{"contributes":{"views":{"scm":[],"explorer":[],"scm":[]},"commands":[],"views":{}},"x":{"views":{"no":1}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"views", "commands"}; !reflect.DeepEqual(order.Contributes, want) {
		t.Errorf("contributes order = %v, want %v (first position of a repeated key)", order.Contributes, want)
	}
	// The second "views" replaces the value; its keys are recorded too, after
	// the first object's. Only the last value is iterated, so the extra keys
	// do not matter: orderedKeys looks each up in the final object.
	if want := []string{"scm", "explorer"}; !reflect.DeepEqual(order.Views[:2], want) {
		t.Errorf("views order = %v, want %v first", order.Views, want)
	}
}

func BenchmarkParseManifest(b *testing.B) {
	src := upstream.RequireSource(b)
	data, err := os.ReadFile(filepath.Join(src, "extensions", "typescript-language-features", "package.json"))
	if err != nil {
		b.Fatal(err)
	}
	b.Run("decodeManifest", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for b.Loop() {
			if _, _, err := ParseManifest(data); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("encoding/json", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for b.Loop() {
			if _, err := stdlibManifest(data); err != nil {
				b.Fatal(err)
			}
		}
	})
}
