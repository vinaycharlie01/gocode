package protocol

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

// peer is the other end of a session: it reads frames into a channel and
// writes raw frames.
type peer struct {
	t      *testing.T
	conn   net.Conn
	frames chan Frame
}

func newSession(t *testing.T) (*Persistent, *peer, func() error) {
	t.Helper()
	a, b := net.Pipe()
	p := NewPersistent(a)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	var runErr error
	go func() {
		runErr = p.Run(ctx)
		close(finished)
	}()
	wait := func() error {
		select {
		case <-finished:
			return runErr
		case <-time.After(time.Second):
			t.Fatal("Run did not return")
			return nil
		}
	}
	pr := &peer{t: t, conn: b, frames: make(chan Frame, 64)}
	go func() {
		defer close(pr.frames)
		var r FrameReader
		buf := make([]byte, 4096)
		for {
			n, err := b.Read(buf)
			r.Push(buf[:n])
			for {
				f, ok := r.Next()
				if !ok {
					break
				}
				pr.frames <- f
			}
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		cancel()
		if err := b.Close(); err != nil {
			t.Logf("close peer: %v", err)
		}
		<-finished
	})
	return p, pr, wait
}

func (pr *peer) write(f Frame) {
	pr.t.Helper()
	if _, err := pr.conn.Write(AppendFrame(nil, f)); err != nil {
		pr.t.Fatalf("peer write: %v", err)
	}
}

// next returns the next frame that is not a KeepAlive.
func (pr *peer) next(timeout time.Duration) (Frame, bool) {
	pr.t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case f, ok := <-pr.frames:
			if !ok {
				return Frame{}, false
			}
			if f.Type == FrameKeepAlive {
				continue
			}
			return f, true
		case <-deadline:
			return Frame{}, false
		}
	}
}

func (pr *peer) expect(want Frame) {
	pr.t.Helper()
	got, ok := pr.next(time.Second)
	if !ok {
		pr.t.Fatalf("no frame, want %v", want)
	}
	if got.Type != want.Type || got.ID != want.ID || got.Ack != want.Ack || string(got.Data) != string(want.Data) {
		pr.t.Fatalf("frame = {%v %d %d %q}, want {%v %d %d %q}", got.Type, got.ID, got.Ack, got.Data, want.Type, want.ID, want.Ack, want.Data)
	}
}

func receive(t *testing.T, p *Persistent) []byte {
	t.Helper()
	select {
	case m := <-p.Messages():
		return m
	case <-time.After(time.Second):
		t.Fatal("no message")
		return nil
	}
}

func TestPersistentSendNumbersMessages(t *testing.T) {
	t.Parallel()
	p, pr, _ := newSession(t)
	if err := p.Send([]byte("a")); err != nil {
		t.Fatal(err)
	}
	pr.expect(Frame{Type: FrameRegular, ID: 1, Ack: 0, Data: []byte("a")})
	pr.write(Frame{Type: FrameRegular, ID: 1, Ack: 1, Data: []byte("x")})
	if got := string(receive(t, p)); got != "x" {
		t.Fatalf("message = %q", got)
	}
	if err := p.Send([]byte("b")); err != nil {
		t.Fatal(err)
	}
	// send acknowledges everything received so far.
	pr.expect(Frame{Type: FrameRegular, ID: 2, Ack: 1, Data: []byte("b")})
}

func TestPersistentReceiveOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		frames []Frame
		want   []string
		replay bool
	}{
		{name: "in order", frames: []Frame{{Type: FrameRegular, ID: 1, Data: []byte("1")}, {Type: FrameRegular, ID: 2, Data: []byte("2")}}, want: []string{"1", "2"}},
		{name: "duplicate dropped", frames: []Frame{{Type: FrameRegular, ID: 1, Data: []byte("1")}, {Type: FrameRegular, ID: 1, Data: []byte("1")}, {Type: FrameRegular, ID: 2, Data: []byte("2")}}, want: []string{"1", "2"}},
		{name: "gap asks replay", frames: []Frame{{Type: FrameRegular, ID: 2, Data: []byte("2")}, {Type: FrameRegular, ID: 1, Data: []byte("1")}}, want: []string{"1"}, replay: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p, pr, _ := newSession(t)
			for _, f := range tt.frames {
				pr.write(f)
			}
			for _, w := range tt.want {
				if got := string(receive(t, p)); got != w {
					t.Fatalf("message = %q, want %q", got, w)
				}
			}
			if tt.replay {
				pr.expect(Frame{Type: FrameReplayRequest})
			}
			select {
			case m := <-p.Messages():
				t.Fatalf("extra message %q", m)
			case <-time.After(50 * time.Millisecond):
			}
		})
	}
}

func TestPersistentAcknowledgesAfterAcknowledgeTime(t *testing.T) {
	t.Parallel()
	p, pr, _ := newSession(t)
	start := time.Now()
	pr.write(Frame{Type: FrameRegular, ID: 1, Data: []byte("x")})
	receive(t, p)
	got, ok := pr.next(AcknowledgeTime + time.Second)
	if !ok {
		t.Fatal("no Ack")
	}
	if got.Type != FrameAck || got.Ack != 1 {
		t.Fatalf("frame = %v ack %d, want Ack 1", got.Type, got.Ack)
	}
	if elapsed := time.Since(start); elapsed < AcknowledgeTime {
		t.Fatalf("Ack after %v, want at least %v", elapsed, AcknowledgeTime)
	}
}

func TestPersistentReplayResendsUnacknowledged(t *testing.T) {
	t.Parallel()
	p, pr, _ := newSession(t)
	for _, s := range []string{"a", "b", "c"} {
		if err := p.Send([]byte(s)); err != nil {
			t.Fatal(err)
		}
		pr.next(time.Second)
	}
	// The peer acknowledges 1, then asks for a replay: 2 and 3 come again.
	pr.write(Frame{Type: FrameAck, Ack: 1})
	pr.write(Frame{Type: FrameReplayRequest})
	pr.expect(Frame{Type: FrameRegular, ID: 2, Data: []byte("b")})
	pr.expect(Frame{Type: FrameRegular, ID: 3, Data: []byte("c")})
}

func TestPersistentPauseHoldsWrites(t *testing.T) {
	t.Parallel()
	p, pr, _ := newSession(t)
	pr.write(Frame{Type: FramePause})
	// Wait until the session saw the pause: a message sent back proves it
	// read past the Pause frame.
	pr.write(Frame{Type: FrameRegular, ID: 1, Data: []byte("x")})
	receive(t, p)
	if err := p.Send([]byte("held")); err != nil {
		t.Fatal(err)
	}
	if f, ok := pr.next(100 * time.Millisecond); ok && f.Type == FrameRegular {
		t.Fatalf("frame written while paused: %v", f.Type)
	}
	pr.write(Frame{Type: FrameResume})
	pr.expect(Frame{Type: FrameRegular, ID: 1, Ack: 1, Data: []byte("held")})
}

func TestPersistentDisconnectEndsRun(t *testing.T) {
	t.Parallel()
	_, pr, wait := newSession(t)
	pr.write(Frame{Type: FrameDisconnect})
	if err := wait(); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("Run = %v, want ErrDisconnected", err)
	}
}

func TestPersistentSendAfterClose(t *testing.T) {
	t.Parallel()
	p, pr, wait := newSession(t)
	pr.write(Frame{Type: FrameDisconnect})
	if err := wait(); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("Run = %v, want ErrDisconnected", err)
	}
	if err := p.Send([]byte("x")); !errors.Is(err, ErrClosed) {
		t.Fatalf("Send = %v, want ErrClosed", err)
	}
}

func TestPersistentSendDoesNotBlockOnSlowPeer(t *testing.T) {
	t.Parallel()
	a, b := net.Pipe()
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Logf("close peer: %v", err)
		}
	})
	p := NewPersistent(a)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- p.Run(ctx) }()
	// Nobody reads b: net.Pipe has no buffer, so a write under the lock
	// would block here.
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		for range 100 {
			if err := p.Send(make([]byte, 64*1024)); err != nil {
				t.Errorf("Send: %v", err)
				return
			}
		}
	}()
	select {
	case <-sent:
	case <-time.After(2 * time.Second):
		t.Fatal("Send blocked on a peer that does not read")
	}
	// The read loop still takes frames while the writer is stuck.
	if _, err := b.Write(AppendFrame(nil, Frame{Type: FrameRegular, ID: 1, Data: []byte("x")})); err != nil {
		t.Fatal(err)
	}
	if got := string(receive(t, p)); got != "x" {
		t.Fatalf("message = %q", got)
	}
	cancel()
	<-done
}
