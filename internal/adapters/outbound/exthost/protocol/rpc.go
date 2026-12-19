package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// MessageType is rpcProtocol.ts MessageType, the first byte of a Regular
// frame's data.
type MessageType uint8

// The MessageType values.
const (
	RequestJSONArgs                  MessageType = 1
	RequestJSONArgsWithCancellation  MessageType = 2
	RequestMixedArgs                 MessageType = 3
	RequestMixedArgsWithCancellation MessageType = 4
	Acknowledged                     MessageType = 5
	Cancel                           MessageType = 6
	ReplyOKEmpty                     MessageType = 7
	ReplyOKVSBuffer                  MessageType = 8
	ReplyOKJSON                      MessageType = 9
	ReplyOKJSONWithBuffers           MessageType = 10
	ReplyErrError                    MessageType = 11
	ReplyErrEmpty                    MessageType = 12
)

// ArgType is rpcProtocol.ts ArgType, the kind of one mixed request argument.
type ArgType uint8

// The ArgType values.
const (
	ArgString                      ArgType = 1
	ArgVSBuffer                    ArgType = 2
	ArgSerializedObjectWithBuffers ArgType = 3
	ArgUndefined                   ArgType = 4
)

// MixedArg is one argument of a mixed request. Value is JSON text for
// ArgString and ArgSerializedObjectWithBuffers and raw bytes for ArgVSBuffer.
type MixedArg struct {
	Type    ArgType
	Value   []byte
	Buffers [][]byte
}

// Message is one decoded rpcProtocol message. Which fields are set depends on
// Type: requests have RPCID, Method and Args or MixedArgs; replies have Body
// (JSON text, a VSBuffer, or the error JSON) and, with buffers, Buffers.
type Message struct {
	Type      MessageType
	Req       uint32
	RPCID     uint8
	Method    string
	Args      []byte // JSON array text of a JSON-args request
	MixedArgs []MixedArg
	Body      []byte
	Buffers   [][]byte
}

// ErrShortMessage means a message ended before a field it declares.
var ErrShortMessage = errors.New("rpc message too short")

// maxShortString and maxMixedArgs are the limits of the u8 length prefixes
// of MessageBuffer.writeShortString and writeMixedArray.
const (
	maxShortString = 255
	maxMixedArgs   = 255
)

func header(t MessageType, req uint32, size int) []byte {
	b := make([]byte, 0, 1+4+size)
	b = append(b, byte(t))
	return binary.BigEndian.AppendUint32(b, req)
}

func appendShort(b []byte, s string) ([]byte, error) {
	if len(s) > maxShortString {
		return nil, fmt.Errorf("short string of %d bytes exceeds %d", len(s), maxShortString)
	}
	return append(append(b, byte(len(s))), s...), nil
}

func appendLong(b, s []byte) []byte {
	return append(binary.BigEndian.AppendUint32(b, uint32(len(s))), s...)
}

// EncodeRequestJSON is MessageIO._requestJSONArgs: args is the JSON text of
// the argument array.
func EncodeRequestJSON(req uint32, rpcID uint8, method string, args []byte, cancellable bool) ([]byte, error) {
	t := RequestJSONArgs
	if cancellable {
		t = RequestJSONArgsWithCancellation
	}
	b := append(header(t, req, 1+1+len(method)+4+len(args)), rpcID)
	b, err := appendShort(b, method)
	if err != nil {
		return nil, fmt.Errorf("encode request %s: %w", method, err)
	}
	return appendLong(b, args), nil
}

// EncodeRequestMixed is MessageIO._requestMixedArgs.
func EncodeRequestMixed(req uint32, rpcID uint8, method string, args []MixedArg, cancellable bool) ([]byte, error) {
	if len(args) > maxMixedArgs {
		return nil, fmt.Errorf("encode request %s: %d arguments exceed %d", method, len(args), maxMixedArgs)
	}
	t := RequestMixedArgs
	if cancellable {
		t = RequestMixedArgsWithCancellation
	}
	b := append(header(t, req, 0), rpcID)
	b, err := appendShort(b, method)
	if err != nil {
		return nil, fmt.Errorf("encode request %s: %w", method, err)
	}
	b = append(b, byte(len(args)))
	for _, a := range args {
		b = append(b, byte(a.Type))
		switch a.Type {
		case ArgString, ArgVSBuffer:
			b = appendLong(b, a.Value)
		case ArgSerializedObjectWithBuffers:
			b = binary.BigEndian.AppendUint32(b, uint32(len(a.Buffers)))
			b = appendLong(b, a.Value)
			for _, buf := range a.Buffers {
				b = appendLong(b, buf)
			}
		case ArgUndefined:
		default:
			return nil, fmt.Errorf("encode request %s: unknown argument type %d", method, a.Type)
		}
	}
	return b, nil
}

// EncodeAcknowledged is MessageIO.serializeAcknowledged.
func EncodeAcknowledged(req uint32) []byte { return header(Acknowledged, req, 0) }

// EncodeCancel is MessageIO.serializeCancel.
func EncodeCancel(req uint32) []byte { return header(Cancel, req, 0) }

// EncodeReplyOKEmpty is the reply to a call whose result is undefined.
func EncodeReplyOKEmpty(req uint32) []byte { return header(ReplyOKEmpty, req, 0) }

// EncodeReplyOKVSBuffer is the reply whose result is a VSBuffer.
func EncodeReplyOKVSBuffer(req uint32, buf []byte) []byte {
	return appendLong(header(ReplyOKVSBuffer, req, 4+len(buf)), buf)
}

// EncodeReplyOKJSON is the reply whose result is the JSON text res.
func EncodeReplyOKJSON(req uint32, res []byte) []byte {
	return appendLong(header(ReplyOKJSON, req, 4+len(res)), res)
}

// EncodeReplyOKJSONWithBuffers is the reply of a SerializableObjectWithBuffers.
func EncodeReplyOKJSONWithBuffers(req uint32, res []byte, buffers [][]byte) []byte {
	b := binary.BigEndian.AppendUint32(header(ReplyOKJSONWithBuffers, req, 0), uint32(len(buffers)))
	b = appendLong(b, res)
	for _, buf := range buffers {
		b = appendLong(b, buf)
	}
	return b
}

// EncodeReplyErr is MessageIO.serializeReplyErr: errJSON is the JSON of
// errors.transformErrorForSerialization, or nil for ReplyErrEmpty.
func EncodeReplyErr(req uint32, errJSON []byte) []byte {
	if errJSON == nil {
		return header(ReplyErrEmpty, req, 0)
	}
	return appendLong(header(ReplyErrError, req, 4+len(errJSON)), errJSON)
}

type reader struct {
	b   []byte
	off int
}

func (r *reader) u8() (uint8, error) {
	if r.off+1 > len(r.b) {
		return 0, ErrShortMessage
	}
	v := r.b[r.off]
	r.off++
	return v, nil
}

func (r *reader) u32() (uint32, error) {
	if r.off+4 > len(r.b) {
		return 0, ErrShortMessage
	}
	v := binary.BigEndian.Uint32(r.b[r.off:])
	r.off += 4
	return v, nil
}

func (r *reader) bytes(n int) ([]byte, error) {
	if n < 0 || r.off+n > len(r.b) {
		return nil, ErrShortMessage
	}
	v := make([]byte, n)
	copy(v, r.b[r.off:])
	r.off += n
	return v, nil
}

func (r *reader) short() (string, error) {
	n, err := r.u8()
	if err != nil {
		return "", err
	}
	b, err := r.bytes(int(n))
	return string(b), err
}

func (r *reader) long() ([]byte, error) {
	n, err := r.u32()
	if err != nil {
		return nil, err
	}
	return r.bytes(int(n))
}

func (r *reader) buffers(count uint32) ([][]byte, error) {
	if uint64(count)*4 > uint64(len(r.b)-r.off) {
		return nil, ErrShortMessage
	}
	out := make([][]byte, 0, count)
	for range count {
		b, err := r.long()
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// Decode parses one message, the data of a Regular frame, as
// RPCProtocol._receiveOneMessage does.
func Decode(data []byte) (Message, error) {
	r := &reader{b: data}
	t, err := r.u8()
	if err != nil {
		return Message{}, fmt.Errorf("decode rpc message: %w", err)
	}
	req, err := r.u32()
	if err != nil {
		return Message{}, fmt.Errorf("decode rpc message: %w", err)
	}
	m := Message{Type: MessageType(t), Req: req}
	if err := decodeBody(r, &m); err != nil {
		return Message{}, fmt.Errorf("decode rpc message type %d: %w", t, err)
	}
	return m, nil
}

func decodeBody(r *reader, m *Message) error {
	var err error
	switch m.Type {
	case RequestJSONArgs, RequestJSONArgsWithCancellation, RequestMixedArgs, RequestMixedArgsWithCancellation:
		if m.RPCID, err = r.u8(); err != nil {
			return err
		}
		if m.Method, err = r.short(); err != nil {
			return err
		}
		if m.Type == RequestJSONArgs || m.Type == RequestJSONArgsWithCancellation {
			m.Args, err = r.long()
			return err
		}
		m.MixedArgs, err = decodeMixed(r)
		return err
	case Acknowledged, Cancel, ReplyOKEmpty, ReplyErrEmpty:
		return nil
	case ReplyOKVSBuffer, ReplyOKJSON, ReplyErrError:
		m.Body, err = r.long()
		return err
	case ReplyOKJSONWithBuffers:
		count, err := r.u32()
		if err != nil {
			return err
		}
		if m.Body, err = r.long(); err != nil {
			return err
		}
		m.Buffers, err = r.buffers(count)
		return err
	}
	return fmt.Errorf("unknown message type %d", m.Type)
}

func decodeMixed(r *reader) ([]MixedArg, error) {
	n, err := r.u8()
	if err != nil {
		return nil, err
	}
	args := make([]MixedArg, n)
	for i := range args {
		t, err := r.u8()
		if err != nil {
			return nil, err
		}
		args[i].Type = ArgType(t)
		switch args[i].Type {
		case ArgString, ArgVSBuffer:
			if args[i].Value, err = r.long(); err != nil {
				return nil, err
			}
		case ArgSerializedObjectWithBuffers:
			count, err := r.u32()
			if err != nil {
				return nil, err
			}
			if args[i].Value, err = r.long(); err != nil {
				return nil, err
			}
			if args[i].Buffers, err = r.buffers(count); err != nil {
				return nil, err
			}
		case ArgUndefined:
		default:
			// Upstream leaves the slot undefined and reads on from the same offset.
			args[i].Type = ArgUndefined
		}
	}
	return args, nil
}
