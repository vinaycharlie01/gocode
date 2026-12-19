package exthost

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinaycharlie01/gocode/internal/adapters/outbound/exthost/protocol"
	"github.com/vinaycharlie01/gocode/internal/upstream"

	"github.com/vinaycharlie01/gocode/internal/adapters/outbound/disk"
	appext "github.com/vinaycharlie01/gocode/internal/application/extensions"
	"github.com/vinaycharlie01/gocode/internal/domain/extension"
)

// bundle is the extension host go run ./port/tools/build/buildexthost writes.
const bundle = "../../../../out-exthost/out/bootstrap-exthost.js"

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func testInitData(t *testing.T) InitData {
	t.Helper()
	dir := t.TempDir()
	return InitData{
		Version:   upstream.Version,
		ParentPID: os.Getpid(),
		Environment: Environment{
			AppName:              "GoCode",
			AppHost:              "desktop",
			AppLanguage:          "en",
			AppURIScheme:         "gocode",
			GlobalStorageHome:    FileURI(filepath.Join(dir, "globalStorage")),
			WorkspaceStorageHome: FileURI(filepath.Join(dir, "workspaceStorage")),
		},
		Extensions:   ExtensionsSnapshot{AllExtensions: []any{}, ActivationEvents: map[string][]string{}, MyExtensions: []ExtensionID{}},
		LogLevel:     LogInfo,
		Loggers:      []any{},
		LogsLocation: FileURI(filepath.Join(dir, "logs")),
		Remote:       Remote{},
		UIKind:       UIKindDesktop,
	}
}

// TestHandshake starts upstream's extension host on each runtime and checks
// Ready, init data, Initialized, then a graceful Terminate.
func TestHandshake(t *testing.T) {
	entry := requireBundle(t)
	for _, tt := range runtimes {
		t.Run(tt.name, func(t *testing.T) {
			runtime := requireRuntime(t, tt.runtime)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var out lockedBuffer
			h, err := Start(ctx, Config{
				Runtime:  runtime,
				Args:     tt.args,
				Entry:    entry,
				Dir:      filepath.Dir(entry),
				InitData: testInitData(t),
				Output:   &out,
			})
			if err != nil {
				t.Fatalf("Start: %v\nhost output:\n%s", err, out.String())
			}
			if err := h.Close(); err != nil {
				t.Fatalf("Close: %v\nhost output:\n%s", err, out.String())
			}
			t.Logf("host output:\n%s", out.String())
		})
	}
}

// TestBoot starts the host, answers its startup calls, sends the
// main-thread initialization and checks that $startExtensionHost resolves
// with no unexpected error reported by the host: a round trip each way.
func TestBoot(t *testing.T) {
	entry := requireBundle(t)
	for _, rt := range runtimes {
		t.Run(rt.name, func(t *testing.T) {
			runtime := requireRuntime(t, rt.runtime)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var out lockedBuffer
			h, err := Start(ctx, Config{Runtime: runtime, Args: rt.args, Entry: entry, Dir: filepath.Dir(entry), InitData: testInitData(t), Output: &out})
			if err != nil {
				t.Fatalf("Start: %v\nhost output:\n%s", err, out.String())
			}
			rpc := NewRPC(h, nil)
			RegisterStartupActors(rpc)
			var mu sync.Mutex
			var unexpected []string
			rpc.Handle(protocol.ProxyMainThreadErrors, "$onUnexpectedError", func(_ context.Context, req Request) (any, error) {
				mu.Lock()
				defer mu.Unlock()
				unexpected = append(unexpected, string(req.Args))
				return nil, nil
			})
			rpcDone := make(chan error, 1)
			go func() { rpcDone <- rpc.Run(ctx) }()

			if err := Boot(ctx, rpc); err != nil {
				t.Errorf("Boot: %v", err)
			}
			if err := h.Close(); err != nil {
				t.Errorf("Close: %v", err)
			}
			if err := <-rpcDone; err != nil {
				t.Errorf("RPC.Run: %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			for _, u := range unexpected {
				t.Errorf("host reported an unexpected error: %s", u)
			}
			if t.Failed() {
				t.Logf("host output:\n%s", out.String())
			}
		})
	}
}

// runtimes are the JavaScript runtimes the host runs on: Bun is the target,
// Node the control (port/notes.md, Milestone 1).
var runtimes = []struct {
	name    string
	runtime string
	args    []string
}{
	{name: "node", runtime: "node"},
	{name: "bun", runtime: "bun", args: []string{"--conditions=module-sync", "--no-env-file"}},
}

func requireBundle(t *testing.T) string {
	t.Helper()
	entry, err := filepath.Abs(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(entry); err != nil {
		t.Skipf("no extension host bundle (go run ./port/tools/build/buildexthost): %v", err)
	}
	return entry
}

func requireRuntime(t *testing.T, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s not installed", name)
	}
	return path
}

func TestConnectionFreeEnv(t *testing.T) {
	t.Parallel()
	got := connectionFreeEnv([]string{"PATH=/bin", "VSCODE_EXTHOST_IPC_HOOK=/tmp/x.sock", "VSCODE_EXTHOST_WILL_SEND_SOCKET=1", "VSCODE_WILL_SEND_MESSAGE_PORT=1", "VSCODE_EXTHOST_IPC_HOOKS=keep"})
	want := []string{"PATH=/bin", "VSCODE_EXTHOST_IPC_HOOKS=keep"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("env = %q, want %q", got, want)
	}
}

// fixtureExtension writes an extension that registers command when it
// activates, and returns its description for the init data. Fixtures are
// written by the test so the repository holds no JavaScript.
func fixtureExtension(t *testing.T, root, name, moduleType string, files map[string]string) map[string]any {
	t.Helper()
	dir := filepath.Join(root, name)
	manifest := map[string]any{"name": name, "publisher": "gocode-test", "version": "1.0.0", "engines": map[string]string{"vscode": "*"}, "main": "./main.js", "activationEvents": []string{"*"}}
	if moduleType != "" {
		manifest["type"] = moduleType
	}
	pkg, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	files["package.json"] = string(pkg)
	for rel, content := range files {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	id := "gocode-test." + name
	desc := map[string]any{
		"identifier":         ExtensionID{Value: id, Lower: id},
		"targetPlatform":     "undefined",
		"isBuiltin":          false,
		"isUserBuiltin":      false,
		"isUnderDevelopment": false,
		"preRelease":         false,
		"extensionLocation":  FileURI(dir),
	}
	for k, v := range manifest {
		desc[k] = v
	}
	return desc
}

// TestExtensionImportsVSCode activates an ES module extension (static
// import of vscode), and a CommonJS one that requires vscode and imports an
// .mjs file that imports it: on Node through module.registerHooks, on Bun
// through the patch's Bun.plugin rewrite (seam/vscode-module-bun).
func TestExtensionImportsVSCode(t *testing.T) {
	entry := requireBundle(t)
	for _, rt := range runtimes {
		t.Run(rt.name, func(t *testing.T) {
			runtime := requireRuntime(t, rt.runtime)
			root := t.TempDir()
			esm := fixtureExtension(t, root, "esm", "module", map[string]string{
				"main.js": "import * as vscode from 'vscode';\nexport function activate() {\n\tvscode.commands.registerCommand('gocode.test.esm', () => vscode.version);\n}\n",
			})
			cjs := fixtureExtension(t, root, "cjs", "", map[string]string{
				"main.js":   "const vscode = require('vscode');\nexports.activate = async () => {\n\tvscode.commands.registerCommand('gocode.test.cjs', () => 1);\n\tconst lazy = await import('./lazy.mjs');\n\tlazy.register();\n};\n",
				"lazy.mjs":  "import { commands } from 'vscode';\nexport function register() {\n\tcommands.registerCommand('gocode.test.mjs', () => 1);\n}\n",
				"other.mjs": "export const unused = true;\n",
			})
			init := testInitData(t)
			for _, ext := range []map[string]any{esm, cjs} {
				id := ext["identifier"].(ExtensionID)
				init.Extensions.AllExtensions = append(init.Extensions.AllExtensions, ext)
				init.Extensions.MyExtensions = append(init.Extensions.MyExtensions, id)
				init.Extensions.ActivationEvents[id.Value] = []string{"*"}
			}

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var out lockedBuffer
			h, err := Start(ctx, Config{Runtime: runtime, Args: rt.args, Entry: entry, Dir: filepath.Dir(entry), InitData: init, Output: &out})
			if err != nil {
				t.Fatalf("Start: %v\nhost output:\n%s", err, out.String())
			}
			// Unhandled calls are logged into the output shown on failure.
			rpc := NewRPC(h, slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
			RegisterStartupActors(rpc)
			var mu sync.Mutex
			commands := map[string]bool{}
			var unexpected []string
			rpc.Handle(protocol.ProxyMainThreadCommands, "$registerCommand", func(_ context.Context, req Request) (any, error) {
				var args []any
				if err := json.Unmarshal(req.Args, &args); err != nil {
					return nil, err
				}
				if id, ok := args[0].(string); ok {
					mu.Lock()
					commands[id] = true
					mu.Unlock()
				}
				return nil, nil
			})
			rpc.Handle(protocol.ProxyMainThreadErrors, "$onUnexpectedError", func(_ context.Context, req Request) (any, error) {
				mu.Lock()
				defer mu.Unlock()
				unexpected = append(unexpected, string(req.Args))
				return nil, nil
			})
			rpcDone := make(chan error, 1)
			go func() { rpcDone <- rpc.Run(ctx) }()

			// $startExtensionHost resolves after the eager (*) extensions
			// activated.
			if err := Boot(ctx, rpc); err != nil {
				t.Errorf("Boot: %v", err)
			}
			if err := h.Close(); err != nil {
				t.Errorf("Close: %v", err)
			}
			if err := <-rpcDone; err != nil {
				t.Errorf("RPC.Run: %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			for _, id := range []string{"gocode.test.esm", "gocode.test.cjs", "gocode.test.mjs"} {
				if !commands[id] {
					t.Errorf("command %s not registered", id)
				}
			}
			for _, u := range unexpected {
				t.Errorf("host reported an unexpected error: %s", u)
			}
			if t.Failed() {
				t.Logf("host output:\n%s", out.String())
			}
		})
	}
}

// TestBootWithBuiltins starts the host with every built-in extension of
// upstream's extensions folder, as the scanner reads them (seam/init-data),
// and asks it to activate one: the host knows a scanned extension and
// answers false for one it was not given (extHostExtensionService.ts
// $activate).
func TestBootWithBuiltins(t *testing.T) {
	entry := requireBundle(t)
	src := upstream.RequireSource(t)
	scanned, err := appext.NewScanner(disk.Disk{}, disk.Disk{}, slog.New(slog.DiscardHandler), appext.Product{Version: upstream.Version}, 0).
		ScanSystem(context.Background(), filepath.Join(src, "extensions"))
	if err != nil {
		t.Fatal(err)
	}
	snap := appext.NewSnapshot(scanned)
	for _, rt := range runtimes {
		t.Run(rt.name, func(t *testing.T) {
			runtime := requireRuntime(t, rt.runtime)
			init := testInitData(t)
			init.Extensions = NewExtensionsSnapshot(snap.All, snap.ActivationEvents, snap.Mine)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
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
			activate := func(id string) bool {
				t.Helper()
				reason := map[string]any{"startup": false, "extensionId": extension.NewIdentifier(id), "activationEvent": "gocode.test"}
				res, err := rpc.Call(ctx, protocol.ProxyExtHostExtensionService, "$activate", []any{extension.NewIdentifier(id), reason}, false)
				if err != nil {
					t.Fatalf("$activate %s: %v", id, err)
				}
				var ok bool
				if err := json.Unmarshal(res, &ok); err != nil {
					t.Fatalf("$activate %s answered %s", id, res)
				}
				return ok
			}
			if !activate("vscode.theme-defaults") {
				t.Errorf("the host does not know vscode.theme-defaults; %d extensions were sent", len(snap.All))
			}
			if activate("gocode.not-scanned") {
				t.Error("the host activated an extension it was not given")
			}
		})
	}
}
