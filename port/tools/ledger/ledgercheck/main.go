// Command ledgercheck prints every place the Units table breaks the legend in
// port/ledger.md and exits 1 if there is one.
//
// Run from the repository root: go run ./port/tools/ledger/ledgercheck
package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/vinaycharlie01/gocode/port/tools/internal/ledger"
)

func main() {
	rows, _, err := ledger.Read(".")
	if err != nil {
		slog.Error("ledgercheck failed", "error", err)
		os.Exit(1)
	}
	problems := ledger.Check(rows)
	for _, p := range problems {
		fmt.Println(p)
	}
	counts := map[string]int{}
	for _, r := range rows {
		counts[r.Status]++
	}
	fmt.Printf("%d units: %d verified, %d ported, %d stub, %d todo, %d removed, %d n/a\n", len(rows), counts["verified"], counts["ported"], counts["stub"], counts["todo"], counts["removed"], counts["n/a"])
	if len(problems) > 0 {
		os.Exit(1)
	}
}
