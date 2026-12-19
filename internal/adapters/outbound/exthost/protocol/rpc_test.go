package protocol

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
)

// Byte layouts follow MessageBuffer: type u8, req u32 BE, then the body.
func TestEncodeRequestJSON(t *testing.T) {
	t.Parallel()
	got, err := EncodeRequestJSON(7, 3, "$m", []byte(`[1]`), false)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{1, 0, 0, 0, 7, 3, 2, '$', 'm', 0, 0, 0, 3, '[', '1', ']'}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	mixed := []MixedArg{
		{Type: ArgString, Value: []byte(`"a"`)},
		{Type: ArgVSBuffer, Value: []byte{0, 1, 2}},
		{Type: ArgSerializedObjectWithBuffers, Value: []byte(`{"$$vscode_buffer_ref$$":0}`), Buffers: [][]byte{{9}}},
		{Type: ArgUndefined},
	}
	reqJSON, err := EncodeRequestJSON(1, 4, "$acceptDocumentsAndEditorsDelta", []byte(`[{}]`), true)
	if err != nil {
		t.Fatal(err)
	}
	reqMixed, err := EncodeRequestMixed(2, 5, "$write", mixed, false)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		data []byte
		want Message
	}{
		{name: "json request", data: reqJSON, want: Message{Type: RequestJSONArgsWithCancellation, Req: 1, RPCID: 4, Method: "$acceptDocumentsAndEditorsDelta", Args: []byte(`[{}]`)}},
		{name: "mixed request", data: reqMixed, want: Message{Type: RequestMixedArgs, Req: 2, RPCID: 5, Method: "$write", MixedArgs: mixed}},
		{name: "acknowledged", data: EncodeAcknowledged(3), want: Message{Type: Acknowledged, Req: 3}},
		{name: "cancel", data: EncodeCancel(4), want: Message{Type: Cancel, Req: 4}},
		{name: "ok empty", data: EncodeReplyOKEmpty(5), want: Message{Type: ReplyOKEmpty, Req: 5}},
		{name: "ok buffer", data: EncodeReplyOKVSBuffer(6, []byte{1}), want: Message{Type: ReplyOKVSBuffer, Req: 6, Body: []byte{1}}},
		{name: "ok json", data: EncodeReplyOKJSON(7, []byte(`7`)), want: Message{Type: ReplyOKJSON, Req: 7, Body: []byte(`7`)}},
		{name: "ok json with buffers", data: EncodeReplyOKJSONWithBuffers(8, []byte(`{}`), [][]byte{{1}, {}}), want: Message{Type: ReplyOKJSONWithBuffers, Req: 8, Body: []byte(`{}`), Buffers: [][]byte{{1}, {}}}},
		{name: "err error", data: EncodeReplyErr(9, []byte(`{"$isError":true}`)), want: Message{Type: ReplyErrError, Req: 9, Body: []byte(`{"$isError":true}`)}},
		{name: "err empty", data: EncodeReplyErr(10, nil), want: Message{Type: ReplyErrEmpty, Req: 10}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Decode(tt.data)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Decode = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestEncodeRequest_methodTooLong(t *testing.T) {
	t.Parallel()
	if _, err := EncodeRequestJSON(1, 1, string(make([]byte, 256)), nil, false); err == nil {
		t.Fatal("a 256-byte method name encoded")
	}
}

func TestDecode_truncated(t *testing.T) {
	t.Parallel()
	full := EncodeReplyOKJSON(1, []byte(`"hello"`))
	for n := range len(full) {
		if _, err := Decode(full[:n]); !errors.Is(err, ErrShortMessage) {
			t.Fatalf("Decode of %d of %d bytes: err = %v, want ErrShortMessage", n, len(full), err)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(EncodeReplyOKJSONWithBuffers(1, []byte(`{}`), [][]byte{{1}}))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Decode(data) // must not panic
	})
}
