// Package exthost starts VS Code's own extension host as a child process and
// speaks its protocol: the IPC socket, the PersistentProtocol session and the
// Ready, init data, Initialized handshake.
//
// Upstream: src/vs/workbench/services/extensions/electron-browser/
// localProcessExtensionHost.ts (_performHandshake, disconnect),
// src/vs/server/node/extensionHostConnection.ts (_listenOnPipe),
// src/vs/workbench/services/extensions/common/extensionHostEnv.ts
// (IPCExtHostConnection) and src/vs/base/parts/ipc/node/ipc.net.ts
// (createRandomIPCHandle).
package exthost

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/vinaycharlie01/gocode/internal/adapters/outbound/exthost/protocol"
)

// HandshakeTimeout is how long each handshake step may take
// (_performHandshake, "took longer than 60s").
const HandshakeTimeout = 60 * time.Second

// GraceTime is how long the host may take to exit after Terminate before it
// is killed (extensionHostStarter.ts extensionHostGraceTimeMs).
const GraceTime = 6000 * time.Millisecond

// linuxSocketPathLimit is ipc.net.ts safeIpcPathLengths[Platform.Linux].
const linuxSocketPathLimit = 108

// The one-byte handshake messages, extensionHostProtocol.ts MessageType.
const (
	msgInitialized byte = 1
	msgReady       byte = 2
	msgTerminate   byte = 3
)

// ErrHandshake wraps every handshake failure.
var ErrHandshake = errors.New("extension host handshake")

// Config says how to start the host.
type Config struct {
	// Runtime is the JavaScript runtime binary (bun or node).
	Runtime string
	// Args come before Entry, for the runtime's own flags.
	Args []string
	// Entry is the bundled bootstrap-exthost.js.
	Entry string
	// Dir is the working directory of the process.
	Dir string
	// Env is added to the current environment.
	Env []string
	// InitData is sent after the host's Ready.
	InitData InitData
	// Output receives the host's stdout and stderr; nil discards them.
	Output io.Writer
	// Logger reports the host's lifecycle; nil uses slog.Default.
	Logger *slog.Logger
}

// Host is a running, initialized extension host.
type Host struct {
	session *protocol.Persistent
	cmd     *exec.Cmd
	logger  *slog.Logger

	runDone chan struct{}
	runErr  error
	exited  chan struct{}
	waitErr error

	closeOnce sync.Once
}

// Start listens on a fresh IPC socket, starts the host with
// VSCODE_EXTHOST_IPC_HOOK naming it, and performs the handshake. The host
// lives until Close or until ctx is done.
func Start(ctx context.Context, cfg Config) (*Host, error) {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	pipe, err := randomIPCHandle()
	if err != nil {
		return nil, err
	}
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "unix", pipe)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", pipe, err)
	}
	// The host connects once; the socket file goes with the listener.
	defer func() {
		if closeErr := listener.Close(); closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
			logger.Warn("close extension host listener", "error", closeErr)
		}
	}()

	args := append(append([]string{}, cfg.Args...), cfg.Entry)
	cmd := exec.CommandContext(ctx, cfg.Runtime, args...)
	cmd.Dir = cfg.Dir
	cmd.Env = append(connectionFreeEnv(os.Environ()), cfg.Env...)
	cmd.Env = append(cmd.Env,
		"VSCODE_EXTHOST_IPC_HOOK="+pipe,
		"VSCODE_HANDLES_UNCAUGHT_ERRORS=true",
	)
	output := cfg.Output
	if output == nil {
		output = io.Discard
	}
	cmd.Stdout = output
	cmd.Stderr = output
	cmd.WaitDelay = GraceTime
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", cfg.Runtime, err)
	}
	h := &Host{cmd: cmd, logger: logger, runDone: make(chan struct{}), exited: make(chan struct{})}
	go func() {
		h.waitErr = cmd.Wait()
		close(h.exited)
	}()
	logger.Info("extension host started", "pid", cmd.Process.Pid, "runtime", cfg.Runtime)

	conn, err := h.accept(ctx, listener)
	if err != nil {
		h.kill()
		return nil, err
	}
	h.session = protocol.NewPersistent(conn)
	go func() {
		h.runErr = h.session.Run(ctx)
		close(h.runDone)
	}()
	if err := h.handshake(ctx, cfg.InitData); err != nil {
		h.kill()
		return nil, err
	}
	logger.Info("extension host initialized", "pid", cmd.Process.Pid)
	return h, nil
}

// accept waits for the host's connection, or its exit.
func (h *Host) accept(ctx context.Context, listener net.Listener) (net.Conn, error) {
	type result struct {
		conn net.Conn
		err  error
	}
	accepted := make(chan result, 1)
	go func() {
		conn, err := listener.Accept()
		accepted <- result{conn, err}
	}()
	timer := time.NewTimer(HandshakeTimeout)
	defer timer.Stop()
	select {
	case r := <-accepted:
		if r.err != nil {
			return nil, fmt.Errorf("%w: accept: %w", ErrHandshake, r.err)
		}
		return r.conn, nil
	case <-h.exited:
		return nil, fmt.Errorf("%w: host exited before connecting: %v", ErrHandshake, h.waitErr)
	case <-timer.C:
		return nil, fmt.Errorf("%w: host did not connect within %v", ErrHandshake, HandshakeTimeout)
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %w", ErrHandshake, ctx.Err())
	}
}

// handshake is _performHandshake: Ready, then the init data, then
// Initialized.
func (h *Host) handshake(ctx context.Context, init InitData) error {
	if err := h.waitFor(ctx, msgReady, "ready"); err != nil {
		return err
	}
	data, err := json.Marshal(init)
	if err != nil {
		return fmt.Errorf("%w: encode init data: %w", ErrHandshake, err)
	}
	if err := h.session.Send(data); err != nil {
		return fmt.Errorf("%w: send init data: %w", ErrHandshake, err)
	}
	return h.waitFor(ctx, msgInitialized, "initialized")
}

func (h *Host) waitFor(ctx context.Context, want byte, name string) error {
	timer := time.NewTimer(HandshakeTimeout)
	defer timer.Stop()
	for {
		select {
		case msg, ok := <-h.session.Messages():
			if !ok {
				<-h.runDone
				return fmt.Errorf("%w: connection ended before %s: %v", ErrHandshake, name, h.runErr)
			}
			if len(msg) == 1 && msg[0] == want {
				return nil
			}
			h.logger.Error("received unexpected message during handshake phase from the extension host", "bytes", len(msg))
		case <-h.exited:
			return fmt.Errorf("%w: host exited before %s: %v", ErrHandshake, name, h.waitErr)
		case <-timer.C:
			return fmt.Errorf("%w: no %s message within %v", ErrHandshake, name, HandshakeTimeout)
		case <-ctx.Done():
			return fmt.Errorf("%w: %w", ErrHandshake, ctx.Err())
		}
	}
}

// Messages yields the host's rpcProtocol messages after the handshake.
func (h *Host) Messages() <-chan []byte { return h.session.Messages() }

// Send sends one rpcProtocol message.
func (h *Host) Send(msg []byte) error {
	if err := h.session.Send(msg); err != nil {
		return fmt.Errorf("send to extension host: %w", err)
	}
	return nil
}

// PID is the host's process id.
func (h *Host) PID() int { return h.cmd.Process.Pid }

// Exited is closed when the host process ends.
func (h *Host) Exited() <-chan struct{} { return h.exited }

// Close is disconnect: it sends Terminate so the host deactivates its
// extensions and exits, and kills it after GraceTime.
func (h *Host) Close() error {
	var err error
	h.closeOnce.Do(func() {
		if sendErr := h.session.Send([]byte{msgTerminate}); sendErr != nil {
			h.logger.Debug("terminate message not sent", "error", sendErr)
		}
		select {
		case <-h.exited:
		case <-time.After(GraceTime):
			h.logger.Warn("extension host did not exit after terminate; killing it", "pid", h.PID())
			h.kill()
		}
		<-h.exited
		// The socket closes with the process, which ends the session.
		<-h.runDone
		var exitErr *exec.ExitError
		if h.waitErr != nil && !errors.As(h.waitErr, &exitErr) {
			err = fmt.Errorf("wait for extension host: %w", h.waitErr)
		}
	})
	return err
}

// connectionKeys are the variables of extensionHostEnv.ts that choose how
// the host connects; clean() removes them before one is written.
var connectionKeys = []string{"VSCODE_EXTHOST_IPC_HOOK", "VSCODE_EXTHOST_WILL_SEND_SOCKET", "VSCODE_WILL_SEND_MESSAGE_PORT"}

// connectionFreeEnv is env without connectionKeys, so a host started from a
// GoCode or VS Code terminal does not inherit its parent's connection.
func connectionFreeEnv(env []string) []string {
	out := make([]string, 0, len(env))
outer:
	for _, kv := range env {
		for _, k := range connectionKeys {
			if strings.HasPrefix(kv, k+"=") {
				continue outer
			}
		}
		out = append(out, kv)
	}
	return out
}

func (h *Host) kill() {
	if err := h.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		h.logger.Warn("kill extension host", "pid", h.cmd.Process.Pid, "error", err)
	}
	<-h.exited
}

// randomIPCHandle is createRandomIPCHandle for Linux and macOS: a socket in
// XDG_RUNTIME_DIR or the temporary directory, the suffix trimmed to fit the
// platform's path limit.
func randomIPCHandle() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("random ipc handle: %w", err)
	}
	suffix := hex.EncodeToString(b[:])
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = os.TempDir()
	}
	if available := max(0, linuxSocketPathLimit-1-len(filepath.Join(base, "vscode-ipc-.sock"))); available < len(suffix) {
		suffix = suffix[:available]
	}
	return filepath.Join(base, "vscode-ipc-"+suffix+".sock"), nil
}
