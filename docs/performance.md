# Performance

Owner decision, 2026-12-19: GoCode is faster and lighter than RSCode and Zed on every benchmark, at any cost. Any cost means any engineering cost: time, custom data structures, harder code in a hot path. It never means a feature cut or a behavior changed to win a number. The port stays 1:1 with VS Code 1.151.0 (AGENTS.md), and the work goes into making each feature cheap.

"Faster" is checked, not claimed. A number in this file names the command that produced it, the machine and the date. A claim with no measurement behind it is a todo in the ledger (`grep -rn '^| perf/' port/ledger/units`), not a result.

## Targets

Every metric is measured for GoCode, RSCode and Zed on the same machine in the same hour, with the same folder (the VS Code 1.151.0 checkout) and a release build of each. GoCode's gate is the lower of the other two plus the metric's noise margin, until it is below both. RSCode's budgets in its `docs/performance.md` (its Studio, against VS Code 1.150.0) are the first numbers to beat; they are not a GoCode measurement.

| Metric | RSCode budget | GoCode gate | Status |
|---|---|---|---|
| Window with the folder | 0.66 s | below RSCode and Zed | not measured (`perf/startup`) |
| Ready, CPU settled | 2.89 s | below RSCode and Zed | not measured (`perf/startup`) |
| Idle CPU, 60 to 90 s after launch | 0.5% of a core | below RSCode and Zed | not measured (`perf/idle`) |
| Quit | 0.13 s | below RSCode and Zed | not measured (`perf/startup`) |
| Peak footprint, all processes | 228 MiB | below RSCode and Zed | not measured (`perf/memory-benchmark`) |
| RSS at 90 s, all processes | 326 MiB | below RSCode and Zed | not measured (`perf/memory-benchmark`) |
| Of that, the extension host | 78 MiB | at most RSCode's: the same upstream host on the same Bun | not measured (`perf/memory-benchmark`) |
| Typing in a 50,000-line file, per edit | under 16 ms at p95 | under 8 ms at p95 | not measured (`perf/frame-time`) |
| Scroll frame, every list and the editor | under 8 ms at median, p95, p99 | under 8 ms at p99, and below RSCode's measured p99 | not measured (`perf/frame-time`) |
| Terminal throughput and typing | no number | above RSCode and Zed | not measured (`perf/terminal`) |
| Open a large file, search the folder | no number | below RSCode and Zed | not measured (`perf/files-search`) |

The extension host is upstream's JavaScript on Bun in both RSCode and GoCode, so the Go side wins only through what Go owns: the protocol, the main-thread services, the GUI, the file and process work. Zed has no second process for extensions; where that alone makes a memory number worse, the row names it and the owner decides, as RSCode's owner did for its RSS gate.

## Stretch target: 30 times

Owner, 2026-12-19: pursue 30 times faster than RSCode and Zed (the brief's 20 times raised to 30), with lower memory than both, on every workload below where it is technically achievable. It is an engineering target, not a guarantee: each row reports the measured ratio against the better of RSCode and Zed, and a row is never called met without the benchmark that shows it. Where a workload has a floor no editor can pass (a display refresh, the same upstream extension host on the same Bun, the kernel's file read), the row says so and the target becomes the work above that floor.

| # | Workload | Ledger row | Floor to state when reporting |
|---|---|---|---|
| 1 | Cold startup, window with the folder | `perf/startup` | process start and first frame on the display |
| 2 | Warm startup | `perf/startup` | as 1 |
| 3 | Workspace ready, CPU settled | `perf/workspace-ready` | the extension host's own activation (same JavaScript as RSCode) |
| 4 | Workspace indexing | `perf/indexing` | reading every file from disk once |
| 5 | Search throughput | `perf/files-search` | upstream uses ripgrep; the same work in Go must beat it |
| 6 | Time to first search result | `perf/files-search` | |
| 7 | File opening | `perf/file-open` | one read of the file |
| 8 | Large-file editing | `perf/large-file-edit` | |
| 9 | Typing latency, key to pixels | `perf/frame-time` | the display refresh (8.3 ms at 120 Hz); measured as the work before the frame is handed over |
| 10 | Syntax highlighting | `perf/syntax` | |
| 11 | Git operations | `perf/git` | the git executable when upstream's git extension runs it |
| 12 | Memory | `perf/memory-benchmark` | the extension host's heap on Bun |
| 13 | CPU utilization under load | `perf/cpu` | |
| 14 | Idle resource use | `perf/idle` | |
| 15 | Extension activation | `perf/extension-activation` | the extension's own code on Bun |
| 16 | Shutdown | `perf/shutdown` | |
| 17 | Long-running stability (memory, goroutines, handles over hours) | `perf/stability` | |

When GoCode loses a row to either competitor: profile it (CPU, allocations, blocking, trace), find the bottleneck, change the algorithm or the architecture, measure again with `benchstat`, and record the before and after in `port/notes.md`. A loss is never hidden by a narrower workload, a disabled feature, a warmed cache the others do not get, or `GOGC=off`.

## Measured so far

`go test -run '^$' -bench . -benchmem ./internal/adapters/outbound/exthost/protocol`, 2026-12-19, the cloud container (4 vCPU Intel Xeon 2.30 GHz, Linux), go 1.24:

| Benchmark | Result | Allocations |
|---|---|---|
| AppendFrame, 1 KiB | 13.6 ns | 0 |
| FrameReader, 64 frames of 1 KiB per socket chunk | 24.9 µs, 2.66 GB/s | 64 (one copy per frame) |
| FrameReader, 64 frames of 64 KiB | 1.06 ms, 3.97 GB/s | 64 |
| Decode of a JSON-args request | 92 ns | 3 |
| PersistentProtocol round trip, 1 KiB, over a Unix socket | 5.7 µs | 3 |
| PersistentProtocol stream, 1 KiB messages | 1.59 µs a message, 646 MB/s | 2 |

`go test -run '^$' -bench . -benchmem -count=3 ./internal/domain/extension ./internal/application/extensions`, same machine, upstream 1.151.0's 96 built-in extensions:

| Benchmark | Result | Allocations |
|---|---|---|
| ParseManifest, typescript-language-features' package.json, GoCode decoder | 450 µs, 284 MB/s, 296 KB | 6,973 |
| The same with encoding/json (reference, not used) | 1,250 µs, 101 MB/s, 555 KB | 7,000 |
| ScanSystem, 96 built-ins, 1 worker | 13.9 ms, 7.0 MB | 114,113 |
| ScanSystem, 96 built-ins, 4 workers | 7.7 to 8.7 ms, 6.9 MB | 114,105 |

Before the one-pass decoder (encoding/json plus a second pass for the key order of `contributes`), the scan took 36 ms with one worker and 19 ms with four. VS Code's own scan of the same folders, and RSCode's and Zed's equivalents, are not measured yet; the ratio against them is open (`perf/startup`).

The first run of the FrameReader benchmark found a quadratic copy: each frame moved the rest of the buffer to the front, 469 MB/s for 64 KiB frames. A read offset with one compaction per chunk made it 3.7 to 4.8 times faster and the stream 1.8 times faster (2.9 to 1.6 µs a message). This is why every hot path gets a benchmark before it is called done.

## Strict rules

These hold for every change. A change that breaks one is not merged; a rule that must bend for a reason gets an owner decision in `port/notes.md` first.

1. The GUI goroutine never waits. No file read, `stat`, process start, socket read or write, no blocking channel send, no lock that another goroutine can hold across I/O or a channel operation. Work goes to a goroutine an adapter owns; the result comes back through a channel the frame loop drains without blocking, and the window is invalidated.
2. Every goroutine has an owner, a `context.Context`, an exit, and a test that sees it exit. The owner starts it, cancels it, and waits for it (a `sync.WaitGroup` or a done channel) before its own `Run` or `Close` returns. No goroutine is started from a constructor or an `init`.
3. Only the sending owner closes a channel. Receivers never close. Closing a channel is how a lifetime is broadcast (`Host.exited`, `Persistent.done`); a value is how one result is handed over.
4. Every blocking channel operation selects on `ctx.Done()` or the owner's done channel too, so shutdown can never deadlock on a peer that left.
5. Channel shape is a decision with its reason in a comment. Unbuffered: a handoff that must synchronize. Bounded buffer: a pipeline stage, sized from a measurement, where a full buffer is the backpressure. A capacity-1 signal channel with a non-blocking send: "something changed, look again", which coalesces any number of wake-ups into one (redraw requests, `Persistent.writeReady`). An unbounded queue (a slice under a mutex plus a signal channel) only where the upstream protocol must never block the sender, as `ProtocolWriter` buffers writes.
6. No mutex is held across I/O, a channel send, or a call into code the package does not own. `Persistent` writes from its own goroutine for this reason: the first version wrote under its lock and could deadlock with a host that stopped reading (`TestPersistentSendDoesNotBlockOnSlowPeer`).
7. Parallel work is bounded. Fan-out (search, file scans, tokenization of many files) uses a fixed pool sized by `runtime.GOMAXPROCS(0)` or a measured smaller number, fed by a channel, with results merged by one goroutine. Never one goroutine per file or per line without a bound.
8. Work in proportion to what is in view or what changed, never to the whole document, tree or list, on any path that runs per frame, per key or per message.
9. No allocation per frame, per key or per message in steady state where the data did not change. Buffers are reused (`append(buf[:0], ...)`), slices preallocated from a known size, `encoding/json` and reflection kept out of per-frame code. `sync.Pool` only where a benchmark shows it wins. Each hot path's benchmark reports allocations, and allocations per operation are a gate: they do not depend on the machine.
10. No quadratic step hiding in a loop: no repeated `copy` of the rest of a buffer, no `append` to the front, no linear search per element of a growing list. A benchmark at two sizes shows the scaling.
11. Profile before optimizing, and measure before and after. A change to a hot path comes with `benchstat` of `-count 10` runs from before and after, on the same machine in the same hour, in the commit message or `port/notes.md`. A regression beyond the noise is fixed before merging, not after.
12. Memory has a budget like time. Large buffers are released or shrunk after a peak; a slice that keeps a large backing array alive is copied out. `GOGC` and `GOMEMLIMIT` are set from a measured budget, not guessed.
13. `go test -race ./...` passes on every change. A data race is a bug of class 3 whatever the benchmark says.
14. Atomics and lock-free structures only where a benchmark shows the mutex is the bottleneck; a mutex with short critical sections is the default. Channels pass ownership and events, mutexes guard shared state, atomics hold simple counters and flags; immutable snapshots (copy-on-write) let the GUI read a document, a tree or a screen without a lock.
15. Compare equivalent functionality on equivalent workloads: the same files, extensions, settings and machine for GoCode, RSCode and Zed, with each editor's defaults stated. Never tune a benchmark to the code, skip work the other editors do, remove or defer a feature, or weaken compatibility to get a better number. A GoCode number counts only with every 1:1 feature of the measured path present.
16. Worker pools are per workload and separate for CPU work (parsing, tokenizing, matching: `GOMAXPROCS` workers) and I/O work (reads, stats, processes: a measured larger bound). Each pool has a bounded queue whose full state is the backpressure, priorities where the user waits (the visible file before the rest of the folder), cancellation by context, a graceful drain on shutdown, errors returned to the submitter, and metrics: queue length, saturation, worker utilization. `singleflight` collapses duplicate requests for the same key (a file's stat, a grammar load).
17. Garbage collection is never disabled to improve a number. `unsafe` only with a benchmark that shows the gain and a review of the invariant it relies on, named in a comment.

## Goroutines and channels in GoCode

Go's goroutines are cheap (a few KiB of stack each) and its channels make ownership explicit. The port uses them to keep every process, socket and disk operation off the GUI goroutine, and to keep each lifetime in one place. The patterns, with the code that uses them today:

**One owner, several goroutines, one exit.** `Persistent.Run` (`internal/adapters/outbound/exthost/protocol/persistent.go`) starts the read loop, the queued writer and the keep-alive ticker, waits in one `select` for the first of: context done, read error, write error, socket timeout, then stops all three and waits for them before it returns. Callers see one call that blocks for the session's life and leaves nothing behind.

```go
select {
case <-ctx.Done():
	err = ctx.Err()
case err = <-readErr:
	readDone = true
case <-p.timedOut:
	err = ErrSocketTimeout
case err = <-writeErr:
}
cancel()      // stops keep-alive
p.shutdown()  // closes done: the writer exits
p.conn.Close() // the read loop's Read returns
```

**A queue that never blocks the sender, drained by one writer.** `writeRawLocked` appends to a slice and signals a capacity-1 channel; `writeLoop` takes the whole queue under the lock and writes it without the lock. Many wake-ups coalesce into one drain, and a host that stops reading stalls only the writer, never the read loop or the RPC handlers.

```go
p.writeQueue = append(p.writeQueue, b)
select {
case p.writeReady <- struct{}{}: // wake the writer
default: // already woken: it will see this frame too
}
```

**Close as a broadcast.** `Host` closes `exited` once `cmd.Wait` returns. Any number of goroutines `select` on it (the handshake, `Close`, the RPC) without a list of listeners.

**One goroutine per request, cancelled by the peer.** `RPC.receiveRequest` (`internal/adapters/outbound/exthost/rpc.go`) runs each handler on its own goroutine with a context that a Cancel message from the host cancels; `RPC.Run` waits for every handler before it returns.

Planned, each with its benchmark before it is called ported:

- Terminal: a pty reader goroutine feeds a bounded channel of chunks to one parser goroutine that owns the screen state; the GUI takes a snapshot when it draws, woken by a coalescing signal. A full channel stops reading from the pty, which is the backpressure the kernel already gives a slow reader.
- Search and file scans: a bounded worker pool over a channel of paths, results merged by one goroutine, cancelled by the next query's context.
- File watching: events coalesced per path in one goroutine and delivered in batches, as upstream's watcher batches them.

## Tooling and runtime monitoring

Every hot path is measured with `go test -bench -benchmem` and compared with `benchstat`; a regression is investigated with `go tool pprof` (CPU, heap, allocations, mutex and block profiles) and `go tool trace` (scheduler, GC, blocking). The running app will expose `runtime/metrics` (heap, GC cycles and pauses, goroutine count, scheduler latency) and per-pool queue metrics to a local performance view and to the benchmark harness, never to a network service: this is local performance monitoring, not telemetry (the telemetry decision in port/ledger.md).

## Gates

| Gate | Command | Fails when |
|---|---|---|
| Extension host protocol | `go test -run '^$' -bench . -benchmem ./internal/adapters/outbound/exthost/protocol` | no automatic failure yet: the numbers above are the baseline (`perf/exthost-protocol`) |
| Races | `go test -race ./...` | any race |
| Goroutine exits | the package tests of each owner (`TestPersistentDisconnectEndsRun`, `TestRPCCallFailsWhenConnectionEnds`, `TestHandshake`) | a `Run` or `Close` that does not return |

Timing gates run on a quiet machine by hand before a release and after a change to a hot path; a shared CI runner varies by more than the margins. Allocation gates can run anywhere.
