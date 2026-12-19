// Package protocol is the wire format between GoCode and VS Code's extension
// host: PersistentProtocol frames and rpcProtocol messages.
//
// Upstream: src/vs/base/parts/ipc/common/ipc.net.ts (ProtocolMessageType,
// ProtocolConstants, ProtocolReader, ProtocolWriter) and
// src/vs/workbench/services/extensions/common/rpcProtocol.ts (MessageType,
// ArgType, MessageBuffer, MessageIO).
package protocol

import (
	"encoding/binary"
	"fmt"
)

// HeaderLength is ProtocolConstants.HeaderLength: type u8, id u32 BE, ack u32
// BE, data length u32 BE.
const HeaderLength = 13

// FrameType is ipc.net.ts ProtocolMessageType.
type FrameType uint8

// The ProtocolMessageType values; 4 is unused upstream.
const (
	FrameNone          FrameType = 0
	FrameRegular       FrameType = 1
	FrameControl       FrameType = 2
	FrameAck           FrameType = 3
	FrameDisconnect    FrameType = 5
	FrameReplayRequest FrameType = 6
	FramePause         FrameType = 7
	FrameResume        FrameType = 8
	FrameKeepAlive     FrameType = 9
)

func (t FrameType) String() string {
	switch t {
	case FrameNone:
		return "None"
	case FrameRegular:
		return "Regular"
	case FrameControl:
		return "Control"
	case FrameAck:
		return "Ack"
	case FrameDisconnect:
		return "Disconnect"
	case FrameReplayRequest:
		return "ReplayRequest"
	case FramePause:
		return "PauseWriting"
	case FrameResume:
		return "ResumeWriting"
	case FrameKeepAlive:
		return "KeepAlive"
	}
	return fmt.Sprintf("FrameType(%d)", uint8(t))
}

// Frame is one ProtocolMessage.
type Frame struct {
	Type FrameType
	ID   uint32
	Ack  uint32
	Data []byte
}

// AppendFrame appends the encoding of f to dst, as ProtocolWriter.write does.
func AppendFrame(dst []byte, f Frame) []byte {
	dst = append(dst, byte(f.Type))
	dst = binary.BigEndian.AppendUint32(dst, f.ID)
	dst = binary.BigEndian.AppendUint32(dst, f.Ack)
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(f.Data)))
	return append(dst, f.Data...)
}

// FrameReader accumulates socket chunks and yields whole frames, as
// ProtocolReader.acceptChunk does. It is not safe for concurrent use.
type FrameReader struct {
	buf []byte
}

// Push appends a chunk read from the socket.
func (r *FrameReader) Push(chunk []byte) {
	r.buf = append(r.buf, chunk...)
}

// Next returns the next whole frame, or false when more bytes are needed.
// The frame's Data is a copy, so it stays valid after later pushes.
func (r *FrameReader) Next() (Frame, bool) {
	if len(r.buf) < HeaderLength {
		return Frame{}, false
	}
	size := int(binary.BigEndian.Uint32(r.buf[9:13]))
	if len(r.buf) < HeaderLength+size {
		return Frame{}, false
	}
	f := Frame{
		Type: FrameType(r.buf[0]),
		ID:   binary.BigEndian.Uint32(r.buf[1:5]),
		Ack:  binary.BigEndian.Uint32(r.buf[5:9]),
		Data: append([]byte(nil), r.buf[HeaderLength:HeaderLength+size]...),
	}
	rest := copy(r.buf, r.buf[HeaderLength+size:])
	r.buf = r.buf[:rest]
	return f, true
}

// Buffered reports the bytes waiting for the rest of a frame.
func (r *FrameReader) Buffered() int { return len(r.buf) }
