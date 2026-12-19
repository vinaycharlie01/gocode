package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinaycharlie01/gocode/internal/upstream"
)

func TestParseAPI(t *testing.T) {
	t.Parallel()
	src := "declare module 'vscode' {\n" +
		"\texport const version: string;\n" +
		"\texport namespace commands {\n" +
		"\t\texport function registerCommand(command: string): Disposable;\n" +
		"\t\texport function registerCommand(command: string, thisArg: any): Disposable;\n" +
		"\t\texport function executeCommand<T>(command: string): Thenable<T>;\n" +
		"\t}\n" +
		"\texport class Disposable {\n" +
		"\t\tstatic from(): Disposable;\n" +
		"\t}\n" +
		"\texport namespace env {\n" +
		"\t\texport const appName: string;\n" +
		"\t\texport let logLevel: LogLevel;\n" +
		"\t}\n" +
		"}\n"
	rows, err := ParseAPI(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, r.API+":"+r.Kind)
	}
	want := "version:const commands.registerCommand:function commands.executeCommand:function env.appName:const env.logLevel:const"
	if strings.Join(got, " ") != want {
		t.Fatalf("rows = %s, want %s", strings.Join(got, " "), want)
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		row  Row
		ok   bool
	}{
		{name: "unsupported", row: Row{API: "a", Status: "unsupported"}, ok: true},
		{name: "unknown status", row: Row{API: "a", Status: "done"}},
		{name: "partial without gap", row: Row{API: "a", Status: "partial", Evidence: "go test x"}},
		{name: "partial without evidence", row: Row{API: "a", Status: "partial", Gaps: "g"}},
		{name: "implemented with gap", row: Row{API: "a", Status: "implemented", Gaps: "g", Evidence: "go test x"}},
		{name: "implemented", row: Row{API: "a", Status: "implemented", Evidence: "go test x"}, ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if errs := Check([]Row{tt.row}); (len(errs) == 0) != tt.ok {
				t.Fatalf("Check = %v, want ok %v", errs, tt.ok)
			}
		})
	}
}

func TestMergeKeepsHandEditedCells(t *testing.T) {
	t.Parallel()
	got := Merge([]Row{{API: "a", Kind: "function", Status: "unsupported"}, {API: "b", Kind: "const", Status: "unsupported"}},
		map[string]Row{"a": {API: "a", Status: "partial", Gaps: "g", Evidence: "e"}, "gone": {API: "gone"}})
	if len(got) != 2 || got[0].Status != "partial" || got[0].Gaps != "g" || got[0].Evidence != "e" || got[1].Status != "unsupported" {
		t.Fatalf("Merge = %+v", got)
	}
}

// TestMatrixIsCurrent fails when the checked-in matrix misses an API of the
// pinned upstream, or keeps one upstream no longer has.
func TestMatrixIsCurrent(t *testing.T) {
	src := upstream.RequireSource(t)
	dts := filepath.Join(src, "src", "vscode-dts")
	f, err := os.Open(filepath.Join(dts, "vscode.d.ts"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	api, err := ParseAPI(f)
	if err != nil {
		t.Fatal(err)
	}
	proposed, err := ProposedAPIs(dts)
	if err != nil {
		t.Fatal(err)
	}
	m, err := os.Open(filepath.Join("..", "..", "..", "..", matrixPath))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	rows, err := ReadMatrix(m)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, r := range append(api, proposed...) {
		want[r.API] = true
		if _, ok := rows[r.API]; !ok {
			t.Errorf("matrix misses %s: go run ./port/tools/generate/genapimatrix", r.API)
		}
	}
	for api := range rows {
		if !want[api] {
			t.Errorf("matrix keeps %s, which 1.151.0 does not export", api)
		}
	}
}
