package protocol

import (
	"context"
	"net"
	"path/filepath"
	"testing"
)

// The benchmarks of the extension host path (docs/performance.md, "Gates"):
// go test -run '^$' -bench . -benchmem ./internal/adapters/outbound/exthost/protocol

var benchPayloads = []struct {
	name string
	size int
}{
	{name: "64B", size: 64},
	{name: "1KiB", size: 1 << 10},
	{name: "64KiB", size: 64 << 10},
}

func BenchmarkAppendFrame(b *testing.B) {
	for _, p := range benchPayloads {
		b.Run(p.name, func(b *testing.B) {
			data := make([]byte, p.size)
			buf := make([]byte, 0, HeaderLength+p.size)
			b.SetBytes(int64(HeaderLength + p.size))
			b.ReportAllocs()
			for b.Loop() {
				buf = AppendFrame(buf[:0], Frame{Type: FrameRegular, ID: 1, Ack: 1, Data: data})
			}
		})
	}
}

func BenchmarkFrameReader(b *testing.B) {
	for _, p := range benchPayloads {
		b.Run(p.name, func(b *testing.B) {
			// 64 frames per chunk, as a socket read delivers them.
			var chunk []byte
			for range 64 {
				chunk = AppendFrame(chunk, Frame{Type: FrameRegular, ID: 1, Data: make([]byte, p.size)})
			}
			b.SetBytes(int64(len(chunk)))
			b.ReportAllocs()
			var r FrameReader
			for b.Loop() {
				r.Push(chunk)
				for {
					if _, ok := r.Next(); !ok {
						break
					}
				}
			}
		})
	}
}

func BenchmarkDecodeRequestJSON(b *testing.B) {
	args := []byte(`[{"resource":{"$mid":1,"path":"/a/b/c.ts","scheme":"file"},"versionId":3,"lines":["const x = 1;"]}]`)
	msg, err := EncodeRequestJSON(42, uint8(ProxyMainThreadDocuments), "$acceptModelChanged", args, false)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(msg)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Decode(msg); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPersistentRoundTrip sends a message from one session to another
// over a Unix socket and waits for it: the latency of one message between
// GoCode and the host, with both sides' goroutines (reader, writer,
// keep-alive) running.
func BenchmarkPersistentRoundTrip(b *testing.B) {
	for _, p := range benchPayloads {
		b.Run(p.name, func(b *testing.B) {
			sender, receiver := sessionPair(b)
			data := make([]byte, p.size)
			b.SetBytes(int64(p.size))
			b.ReportAllocs()
			for b.Loop() {
				if err := sender.Send(data); err != nil {
					b.Fatal(err)
				}
				<-receiver.Messages()
			}
		})
	}
}

// BenchmarkPersistentThroughput streams messages without waiting for each
// one: the rate the queued writer sustains.
func BenchmarkPersistentThroughput(b *testing.B) {
	sender, receiver := sessionPair(b)
	data := make([]byte, 1<<10)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	done := make(chan struct{})
	n := 0
	go func() {
		defer close(done)
		for range receiver.Messages() {
			n++
			if n == b.N {
				return
			}
		}
	}()
	for range b.N {
		if err := sender.Send(data); err != nil {
			b.Fatal(err)
		}
	}
	<-done
}

func sessionPair(b *testing.B) (*Persistent, *Persistent) {
	b.Helper()
	path := filepath.Join(b.TempDir(), "s.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		b.Fatal(err)
	}
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			b.Error(err)
		}
		accepted <- c
	}()
	client, err := net.Dial("unix", path)
	if err != nil {
		b.Fatal(err)
	}
	server := <-accepted
	if err := ln.Close(); err != nil {
		b.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	sender, receiver := NewPersistent(client), NewPersistent(server)
	done := make(chan struct{}, 2)
	for _, s := range []*Persistent{sender, receiver} {
		go func() {
			if err := s.Run(ctx); err != nil && ctx.Err() == nil {
				b.Error(err)
			}
			done <- struct{}{}
		}()
	}
	b.Cleanup(func() {
		cancel()
		<-done
		<-done
	})
	return sender, receiver
}
