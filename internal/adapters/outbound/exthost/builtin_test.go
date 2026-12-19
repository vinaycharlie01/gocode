package exthost

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
	"time"

	"github.com/vinaycharlie01/gocode/internal/adapters/outbound/disk"
	"github.com/vinaycharlie01/gocode/internal/adapters/outbound/exthost/protocol"
	appext "github.com/vinaycharlie01/gocode/internal/application/extensions"
	"github.com/vinaycharlie01/gocode/internal/domain/extension"
	"github.com/vinaycharlie01/gocode/internal/upstream"
)

// builtExtensions is the folder go run ./port/tools/build/buildextensions writes.
const builtExtensions = "../../../../out-extensions/extensions"

func requireBuiltExtensions(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(builtExtensions)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "git", "dist", "main.js")); err != nil {
		t.Skipf("no built extensions (go run ./port/tools/build/buildextensions): %v", err)
	}
	return dir
}

// knownActivationFailures are the built-in extensions whose activation still
// throws, with what is missing (gaps of seam/main-thread-actors and
// seam/init-data). An extension leaving or joining the list fails the test.
var knownActivationFailures = map[string]string{
	"vscode.extension-editing":        "appRoot is not filled in the init data, so product.json is not found",
	"vscode.microsoft-authentication": "no MainThreadSecretState actor",
	"vscode.npm":                      "no MainThreadWorkspace actor",
}

var unhandled = regexp.MustCompile(`no handler for extension host request" actor=(\S+) method=(\S+)`)

// activationErrors matches what RegisterStartupActors logs for
// $onExtensionActivationError: the extension id and the error.
var activationErrors = regexp.MustCompile(`extension error" method=\$onExtensionActivationError args="\[\{\\"value\\":\\"([^\\]+)\\".{0,400}?message\\":\\"((?:[^\\]|\\[^"])*)`)

// TestActivateBuiltExtensions activates upstream's built-in extensions that
// have code, compiled by buildextensions, and reports the main-thread calls
// nothing answers yet: the list of seam/main-thread-actors still to port.
func TestActivateBuiltExtensions(t *testing.T) {
	entry := requireBundle(t)
	dir := requireBuiltExtensions(t)
	scanned, err := appext.NewScanner(disk.Disk{}, disk.Disk{}, slog.New(slog.DiscardHandler), appext.Product{Version: upstream.Version}, 0).
		ScanSystem(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	snap := appext.NewSnapshot(scanned)
	var withCode []string
	for _, e := range scanned {
		if _, ok := e.Description["main"]; ok {
			withCode = append(withCode, e.Description.ID())
		}
	}
	sort.Strings(withCode)
	if len(withCode) < 25 {
		t.Fatalf("%d built-in extensions with code scanned from %s, want the 30 that upstream bundles", len(withCode), dir)
	}
	for _, rt := range runtimes {
		t.Run(rt.name, func(t *testing.T) {
			runtime := requireRuntime(t, rt.runtime)
			init := testInitData(t)
			init.Extensions = NewExtensionsSnapshot(snap.All, snap.ActivationEvents, snap.Mine)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			var out lockedBuffer
			h, err := Start(ctx, Config{Runtime: runtime, Args: rt.args, Entry: entry, Dir: filepath.Dir(entry), InitData: init, Output: &out})
			if err != nil {
				t.Fatalf("Start: %v\nhost output:\n%s", err, out.String())
			}
			rpc := NewRPC(h, slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
			RegisterStartupActors(rpc)
			rpcDone := make(chan error, 1)
			go func() { rpcDone <- rpc.Run(ctx) }()
			defer func() {
				if err := h.Close(); err != nil {
					t.Errorf("Close: %v", err)
				}
				if err := <-rpcDone; err != nil {
					t.Errorf("RPC.Run: %v", err)
				}
				if t.Failed() {
					t.Logf("host output:\n%s", out.String())
				}
			}()
			if err := Boot(ctx, rpc); err != nil {
				t.Fatalf("Boot: %v", err)
			}
			activated := 0
			for _, id := range withCode {
				reason := map[string]any{"startup": false, "extensionId": extension.NewIdentifier(id), "activationEvent": "gocode.test"}
				actx, acancel := context.WithTimeout(ctx, 20*time.Second)
				res, err := rpc.Call(actx, protocol.ProxyExtHostExtensionService, "$activate", []any{extension.NewIdentifier(id), reason}, false)
				acancel()
				if err != nil {
					t.Errorf("$activate %s: %v", id, err)
					continue
				}
				var ok bool
				if err := json.Unmarshal(res, &ok); err != nil || !ok {
					t.Errorf("$activate %s answered %s", id, res)
					continue
				}
				activated++
			}
			failed := map[string]bool{}
			for _, f := range activationErrors.FindAllStringSubmatch(out.String(), -1) {
				failed[f[1]] = true
				if cause, known := knownActivationFailures[f[1]]; known {
					t.Logf("known activation failure (%s): %s", cause, f[2])
				} else {
					t.Errorf("activation error: %s %s", f[1], f[2])
				}
			}
			for id := range knownActivationFailures {
				if !failed[id] {
					t.Errorf("%s activates now: remove it from knownActivationFailures and its gap from the ledger", id)
				}
			}
			activated -= len(failed)
			calls := map[string]int{}
			for _, m := range unhandled.FindAllStringSubmatch(out.String(), -1) {
				calls[m[1]+"."+m[2]]++
			}
			t.Logf("%d of %d extensions with code activated without an error; %d main-thread methods have no handler yet:", activated, len(withCode), len(calls))
			for _, c := range sortedKeys(calls) {
				t.Logf("  %s (%d calls)", c, calls[c])
			}
		})
	}
}

func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
