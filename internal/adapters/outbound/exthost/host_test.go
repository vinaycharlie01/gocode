package exthost

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinaycharlie01/gocode/internal/adapters/outbound/exthost/protocol"
	"github.com/vinaycharlie01/gocode/internal/upstream"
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
