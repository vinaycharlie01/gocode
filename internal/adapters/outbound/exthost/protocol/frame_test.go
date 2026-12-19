package protocol

import (
	"bytes"
	"testing"
)

func TestAppendFrame(t *testing.T) {
	t.Parallel()
	got := AppendFrame(nil, Frame{Type: FrameRegular, ID: 2, Ack: 1, Data: []byte("hi")})
	want := []byte{1, 0, 0, 0, 2, 0, 0, 0, 1, 0, 0, 0, 2, 'h', 'i'}
	if !bytes.Equal(got, want) {
		t.Fatalf("AppendFrame = %v, want %v", got, want)
	}
}

// Every split of two concatenated frames yields the same two frames, as
// ProtocolReader handles any chunking of the socket stream.
func TestFrameReader_anySplit(t *testing.T) {
	t.Parallel()
	first := Frame{Type: FrameRegular, ID: 1, Ack: 0, Data: []byte("hello")}
	second := Frame{Type: FrameAck, ID: 0, Ack: 1, Data: []byte{}}
	stream := AppendFrame(AppendFrame(nil, first), second)
	for split := 0; split <= len(stream); split++ {
		var r FrameReader
		var got []Frame
		for _, chunk := range [][]byte{stream[:split], stream[split:]} {
			r.Push(chunk)
			for {
				f, ok := r.Next()
				if !ok {
					break
				}
				got = append(got, f)
			}
		}
		if len(got) != 2 || got[0].Type != first.Type || string(got[0].Data) != "hello" || got[1].Type != FrameAck || got[1].Ack != 1 || len(got[1].Data) != 0 {
			t.Fatalf("split %d: frames %+v", split, got)
		}
		if r.Buffered() != 0 {
			t.Fatalf("split %d: %d bytes left", split, r.Buffered())
		}
	}
}

func FuzzFrameReader(f *testing.F) {
	f.Add([]byte{1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 1, 'x'}, 3)
	f.Fuzz(func(t *testing.T, data []byte, split int) {
		if split < 0 || split > len(data) {
			return
		}
		var r FrameReader
		r.Push(data[:split])
		for {
			if _, ok := r.Next(); !ok {
				break
			}
		}
		r.Push(data[split:])
		for {
			if _, ok := r.Next(); !ok {
				break
			}
		}
	})
}
