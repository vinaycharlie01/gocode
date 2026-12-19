package protocol

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// The ProtocolConstants of ipc.net.ts that the persistent session uses.
const (
	// AcknowledgeTime is how long a received Regular message may wait for
	// its Ack (ProtocolConstants.AcknowledgeTime).
	AcknowledgeTime = 2000 * time.Millisecond
	// TimeoutTime is how long a sent message may stay unacknowledged while
	// nothing arrives before the socket counts as timed out
	// (ProtocolConstants.TimeoutTime).
	TimeoutTime = 20000 * time.Millisecond
	// KeepAliveSendTime is the period of KeepAlive frames
	// (ProtocolConstants.KeepAliveSendTime).
	KeepAliveSendTime = 5000 * time.Millisecond
	// replayRequestInterval is the least time between two ReplayRequest
	// frames (_receiveMessage, "now - this._lastReplayRequestTime > 10000").
	replayRequestInterval = 10000 * time.Millisecond
	// ackCheckSlack is the 5ms _sendAckCheck adds to its timer.
	ackCheckSlack = 5 * time.Millisecond
	// minTimeoutCheck is the least delay of _recvAckCheck's timer.
	minTimeoutCheck = 500 * time.Millisecond
)

// ErrDisconnected is returned by Run when the other side sent a Disconnect
// frame (PersistentProtocol.onDidDispose).
var ErrDisconnected = errors.New("protocol: peer disconnected")

// ErrSocketTimeout is returned by Run when a sent message stayed
// unacknowledged and nothing arrived for TimeoutTime
// (SocketTimeoutReason.UNACKNOWLEDGED_MESSAGE).
var ErrSocketTimeout = errors.New("protocol: unacknowledged message timeout")

// ErrClosed is returned by Send after the session ended.
var ErrClosed = errors.New("protocol: session closed")

type sentFrame struct {
	frame   Frame
	written time.Time
}

// Persistent is ipc.net.ts PersistentProtocol over one connection: Regular
// messages carry increasing ids, acknowledgements trim the unacknowledged
// queue, gaps ask for a replay, and KeepAlive frames keep the socket open.
// Reconnection (beginAcceptReconnection) is not needed for a local host.
//
// Run owns the reading and the writing goroutine; Send, SendResume and
// SendDisconnect may be called from any goroutine. Writes are queued, as
// ProtocolWriter buffers them, so a peer that stops reading never blocks a
// sender or the read loop.
type Persistent struct {
	conn io.ReadWriteCloser
	now  func() time.Time

	messages chan []byte
	control  chan []byte

	mu                sync.Mutex
	closed            bool
	paused            bool
	pending           [][]byte
	outgoingMsgID     uint32
	outgoingAckID     uint32
	unacked           []sentFrame
	incomingMsgID     uint32
	incomingAckID     uint32
	incomingLastTime  time.Time
	lastReadTime      time.Time
	lastReplayRequest time.Time
	lastSocketTimeout time.Time
	ackTimer          *time.Timer
	timeoutTimer      *time.Timer
	timedOut          chan struct{}
	done              chan struct{}
	sendDisconnected  bool
	writeQueue        [][]byte
	writeReady        chan struct{}
}

// NewPersistent returns a session over conn. Received Regular messages are
// delivered on Messages, Control messages on Control; both close when Run
// returns.
func NewPersistent(conn io.ReadWriteCloser) *Persistent {
	return newPersistent(conn, time.Now)
}

func newPersistent(conn io.ReadWriteCloser, now func() time.Time) *Persistent {
	t := now()
	return &Persistent{
		conn:              conn,
		now:               now,
		messages:          make(chan []byte, 64),
		control:           make(chan []byte, 8),
		lastReadTime:      t,
		lastSocketTimeout: t,
		timedOut:          make(chan struct{}),
		done:              make(chan struct{}),
		writeReady:        make(chan struct{}, 1),
	}
}

// Messages yields the payload of each Regular message in id order.
func (p *Persistent) Messages() <-chan []byte { return p.messages }

// Control yields the payload of each Control message.
func (p *Persistent) Control() <-chan []byte { return p.control }

// Run reads frames until ctx is done, the connection ends, the peer
// disconnects or the socket times out, and sends KeepAlive frames meanwhile.
// It closes the connection and the message channels before it returns.
func (p *Persistent) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		p.keepAlive(ctx)
	}()
	writeErr := make(chan error, 1)
	go func() {
		defer wg.Done()
		writeErr <- p.writeLoop()
	}()

	readErr := make(chan error, 1)
	go func() { readErr <- p.readLoop() }()

	var err error
	readDone := false
	select {
	case <-ctx.Done():
		err = ctx.Err()
	case err = <-readErr:
		readDone = true
	case <-p.timedOut:
		err = ErrSocketTimeout
	case err = <-writeErr:
	}
	cancel()
	p.shutdown()
	if closeErr := p.conn.Close(); closeErr != nil && err == nil {
		err = fmt.Errorf("close connection: %w", closeErr)
	}
	// The read loop ends once the connection is closed.
	if !readDone {
		<-readErr
	}
	wg.Wait()
	close(p.messages)
	close(p.control)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func (p *Persistent) keepAlive(ctx context.Context) {
	ticker := time.NewTicker(KeepAliveSendTime)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.mu.Lock()
			// _sendKeepAlive: a KeepAlive frame carries no id and no ack.
			p.incomingAckID = p.incomingMsgID
			p.writeLocked(Frame{Type: FrameKeepAlive, ID: 0, Ack: p.incomingAckID})
			p.mu.Unlock()
		}
	}
}

func (p *Persistent) readLoop() error {
	var reader FrameReader
	buf := make([]byte, 64*1024)
	for {
		n, err := p.conn.Read(buf)
		if n > 0 {
			p.mu.Lock()
			p.lastReadTime = p.now()
			p.mu.Unlock()
			reader.Push(buf[:n])
			for {
				f, ok := reader.Next()
				if !ok {
					break
				}
				if p.receive(f) {
					return ErrDisconnected
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.EOF
			}
			return fmt.Errorf("read frame: %w", err)
		}
	}
}

// receive is PersistentProtocol._receiveMessage. It reports whether the peer
// disconnected.
func (p *Persistent) receive(f Frame) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if f.Ack > p.outgoingAckID {
		p.outgoingAckID = f.Ack
		for len(p.unacked) > 0 && p.unacked[0].frame.ID <= f.Ack {
			p.unacked = p.unacked[1:]
		}
	}
	switch f.Type {
	case FrameRegular:
		if f.ID <= p.incomingMsgID {
			return false
		}
		if f.ID != p.incomingMsgID+1 {
			now := p.now()
			if now.Sub(p.lastReplayRequest) > replayRequestInterval {
				p.lastReplayRequest = now
				p.writeLocked(Frame{Type: FrameReplayRequest})
			}
			return false
		}
		p.incomingMsgID = f.ID
		p.incomingLastTime = p.now()
		p.sendAckCheckLocked()
		p.deliverLocked(p.messages, f.Data)
	case FrameControl:
		p.deliverLocked(p.control, f.Data)
	case FrameDisconnect:
		return true
	case FrameReplayRequest:
		for _, s := range p.unacked {
			p.writeLocked(s.frame)
		}
		p.recvAckCheckLocked()
	case FramePause:
		p.paused = true
	case FrameResume:
		p.paused = false
		pending := p.pending
		p.pending = nil
		for _, b := range pending {
			p.writeRawLocked(b)
		}
	}
	return false
}

// deliverLocked hands data to a consumer. The session's lock is released
// while it waits, so a slow consumer holds back reading, never writing.
func (p *Persistent) deliverLocked(ch chan []byte, data []byte) {
	select {
	case ch <- data:
		return
	default:
	}
	done := p.done
	p.mu.Unlock()
	select {
	case ch <- data:
	case <-done:
	}
	p.mu.Lock()
}

// Send is PersistentProtocol.send: the message gets the next id and
// acknowledges everything received so far.
func (p *Persistent) Send(data []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrClosed
	}
	p.outgoingMsgID++
	p.incomingAckID = p.incomingMsgID
	f := Frame{Type: FrameRegular, ID: p.outgoingMsgID, Ack: p.incomingAckID, Data: data}
	p.unacked = append(p.unacked, sentFrame{frame: f, written: p.now()})
	p.writeLocked(f)
	p.recvAckCheckLocked()
	return nil
}

// SendResume is PersistentProtocol.sendResume: the peer may write again.
func (p *Persistent) SendResume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.writeLocked(Frame{Type: FrameResume})
}

// SendPause is PersistentProtocol.sendPause: the peer holds its writes.
func (p *Persistent) SendPause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.writeLocked(Frame{Type: FramePause})
}

// SendDisconnect is PersistentProtocol.sendDisconnect, sent once.
func (p *Persistent) SendDisconnect() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sendDisconnected {
		return
	}
	p.sendDisconnected = true
	p.writeLocked(Frame{Type: FrameDisconnect})
}

// sendAckCheckLocked is _sendAckCheck: acknowledge AcknowledgeTime after the
// last received message.
func (p *Persistent) sendAckCheckLocked() {
	if p.incomingMsgID <= p.incomingAckID || p.ackTimer != nil || p.closed {
		return
	}
	since := p.now().Sub(p.incomingLastTime)
	if since >= AcknowledgeTime {
		p.incomingAckID = p.incomingMsgID
		p.writeLocked(Frame{Type: FrameAck, ID: 0, Ack: p.incomingAckID})
		return
	}
	p.ackTimer = time.AfterFunc(AcknowledgeTime-since+ackCheckSlack, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.ackTimer = nil
		p.sendAckCheckLocked()
	})
}

// recvAckCheckLocked is _recvAckCheck: time out when a sent message stays
// unacknowledged and nothing arrives for TimeoutTime. Upstream skips the
// timeout under high event-loop load; a Go reader has no such loop.
func (p *Persistent) recvAckCheckLocked() {
	if p.outgoingMsgID <= p.outgoingAckID || p.timeoutTimer != nil || p.closed || len(p.unacked) == 0 {
		return
	}
	now := p.now()
	sinceOldest := now.Sub(p.unacked[0].written)
	sinceRead := now.Sub(p.lastReadTime)
	sinceTimeout := now.Sub(p.lastSocketTimeout)
	if sinceOldest >= TimeoutTime && sinceRead >= TimeoutTime && sinceTimeout >= TimeoutTime {
		p.lastSocketTimeout = now
		close(p.timedOut)
		p.closed = true
		return
	}
	wait := max(TimeoutTime-sinceOldest, TimeoutTime-sinceRead, TimeoutTime-sinceTimeout, minTimeoutCheck)
	p.timeoutTimer = time.AfterFunc(wait, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.timeoutTimer = nil
		p.recvAckCheckLocked()
	})
}

// writeLocked encodes f and writes it, or queues it while the peer paused
// writing (ProtocolWriter.pause).
func (p *Persistent) writeLocked(f Frame) {
	b := AppendFrame(make([]byte, 0, HeaderLength+len(f.Data)), f)
	if p.paused {
		p.pending = append(p.pending, b)
		return
	}
	p.writeRawLocked(b)
}

// writeRawLocked queues b for the writing goroutine.
func (p *Persistent) writeRawLocked(b []byte) {
	if p.closed {
		return
	}
	p.writeQueue = append(p.writeQueue, b)
	select {
	case p.writeReady <- struct{}{}:
	default:
	}
}

// writeLoop writes queued frames in order until the session ends. Frames
// still queued then are dropped with the connection.
func (p *Persistent) writeLoop() error {
	for {
		select {
		case <-p.done:
			return nil
		case <-p.writeReady:
		}
		p.mu.Lock()
		queue := p.writeQueue
		p.writeQueue = nil
		p.mu.Unlock()
		for _, b := range queue {
			if _, err := p.conn.Write(b); err != nil {
				p.mu.Lock()
				p.closed = true
				p.mu.Unlock()
				return fmt.Errorf("write frame: %w", err)
			}
		}
	}
}

func (p *Persistent) shutdown() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	close(p.done)
	if p.ackTimer != nil {
		p.ackTimer.Stop()
		p.ackTimer = nil
	}
	if p.timeoutTimer != nil {
		p.timeoutTimer.Stop()
		p.timeoutTimer = nil
	}
}
