package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinaycharlie01/gocode/internal/upstream"
)

// The checked-in table matches what the pinned upstream protocol generates.
func TestGenerate_upToDate(t *testing.T) {
	t.Parallel()
	src := upstream.RequireSource(t)
	content, err := os.ReadFile(filepath.Join(src, protocolFile))
	if err != nil {
		t.Fatal(err)
	}
	want, err := generate(content)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../../../internal/adapters/outbound/exthost/protocol/proxyids_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("proxyids_gen.go is stale: go run ./port/tools/generate/genproxyids")
	}
}
