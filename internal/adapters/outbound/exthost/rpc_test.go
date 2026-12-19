package exthost

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/vinaycharlie01/gocode/internal/adapters/outbound/exthost/protocol"
)

// pipeTransport is an in-memory Transport: in feeds RPC, out collects what
// it sends.
type pipeTransport struct {
	in  chan []byte
	out chan []byte
}

func newPipeTransport() *pipeTransport {
	return &pipeTransport{in: make(chan []byte, 16), out: make(chan []byte, 16)}
}

func (p *pipeTransport) Messages() <-chan []byte { return p.in }

func (p *pipeTransport) Send(msg []byte) error {
	p.out <- msg
	return nil
}

func (p *pipeTransport) next(t *testing.T) protocol.Message {
	t.Helper()
	select {
	case raw := <-p.out:
		m, err := protocol.Decode(raw)
		if err != nil {
			t.Fatalf("decode sent message: %v", err)
		}
		return m
	case <-time.After(time.Second):
		t.Fatal("nothing sent")
		return protocol.Message{}
	}
}

func startRPC(t *testing.T) (*RPC, *pipeTransport) {
	t.Helper()
	tr := newPipeTransport()
	rpc := NewRPC(tr, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- rpc.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return rpc, tr
}

func request(t *testing.T, req uint32, proxy protocol.ProxyID, method, args string, cancellable bool) []byte {
	t.Helper()
	msg, err := protocol.EncodeRequestJSON(req, uint8(proxy), method, []byte(args), cancellable)
	if err != nil {
		t.Fatal(err)
	}
	return msg
}

func TestRPCAnswersRequests(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		proxy     protocol.ProxyID
		method    string
		wantType  protocol.MessageType
		wantBody  string
		wantError string
	}{
		{name: "empty reply", proxy: protocol.ProxyMainThreadLogger, method: "$registerLogger", wantType: protocol.ReplyOKEmpty},
		{name: "json reply", proxy: protocol.ProxyMainThreadWindow, method: "$getInitialState", wantType: protocol.ReplyOKJSON, wantBody: `{"isActive":true,"isFocused":true}`},
		{name: "unknown actor", proxy: protocol.ProxyMainThreadDialogs, method: "$showOpenDialog", wantType: protocol.ReplyErrError, wantError: "Unknown actor MainThreadDiaglogs"}, // upstream's sid is spelled so,
		{name: "unknown method", proxy: protocol.ProxyMainThreadWindow, method: "$openUri", wantType: protocol.ReplyErrError, wantError: "Unknown method $openUri on actor MainThreadWindow"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rpc, tr := startRPC(t)
			RegisterStartupActors(rpc)
			tr.in <- request(t, 7, tt.proxy, tt.method, "[]", false)
			// _receiveRequest acknowledges before it answers.
			if ack := tr.next(t); ack.Type != protocol.Acknowledged || ack.Req != 7 {
				t.Fatalf("first message = %v req %d, want Acknowledged 7", ack.Type, ack.Req)
			}
			got := tr.next(t)
			if got.Type != tt.wantType || got.Req != 7 {
				t.Fatalf("reply = %v req %d, want %v 7", got.Type, got.Req, tt.wantType)
			}
			if tt.wantBody != "" && string(got.Body) != tt.wantBody {
				t.Fatalf("body = %s, want %s", got.Body, tt.wantBody)
			}
			if tt.wantError != "" {
				var e struct {
					IsError bool   `json:"$isError"`
					Message string `json:"message"`
				}
				if err := json.Unmarshal(got.Body, &e); err != nil || !e.IsError || e.Message != tt.wantError {
					t.Fatalf("error body = %s, want message %q", got.Body, tt.wantError)
				}
			}
		})
	}
}

func TestRPCCancelCancelsHandler(t *testing.T) {
	t.Parallel()
	rpc, tr := startRPC(t)
	started := make(chan struct{})
	rpc.Handle(protocol.ProxyMainThreadDialogs, "$showOpenDialog", func(ctx context.Context, _ Request) (any, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	tr.in <- request(t, 3, protocol.ProxyMainThreadDialogs, "$showOpenDialog", "[]", true)
	tr.next(t) // Acknowledged
	<-started
	tr.in <- protocol.EncodeCancel(3)
	if got := tr.next(t); got.Type != protocol.ReplyErrError || got.Req != 3 {
		t.Fatalf("reply = %v req %d, want ReplyErrError 3", got.Type, got.Req)
	}
}

func TestRPCCall(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		reply   func(req uint32) []byte
		want    string
		wantErr bool
	}{
		{name: "empty", reply: protocol.EncodeReplyOKEmpty},
		{name: "json", reply: func(req uint32) []byte { return protocol.EncodeReplyOKJSON(req, []byte(`[1,2]`)) }, want: `[1,2]`},
		{name: "error", reply: func(req uint32) []byte {
			return protocol.EncodeReplyErr(req, []byte(`{"$isError":true,"name":"Error","message":"boom"}`))
		}, wantErr: true},
		{name: "empty error", reply: func(req uint32) []byte { return protocol.EncodeReplyErr(req, nil) }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rpc, tr := startRPC(t)
			type result struct {
				body json.RawMessage
				err  error
			}
			done := make(chan result, 1)
			go func() {
				body, err := rpc.Call(context.Background(), protocol.ProxyExtHostExtensionService, "$startExtensionHost", []any{map[string]int{"versionId": 0}}, false)
				done <- result{body, err}
			}()
			req := tr.next(t)
			if req.Type != protocol.RequestJSONArgs || req.Method != "$startExtensionHost" || req.RPCID != uint8(protocol.ProxyExtHostExtensionService) {
				t.Fatalf("request = %v %d.%s", req.Type, req.RPCID, req.Method)
			}
			if string(req.Args) != `[{"versionId":0}]` {
				t.Fatalf("args = %s", req.Args)
			}
			tr.in <- protocol.EncodeAcknowledged(req.Req)
			tr.in <- tt.reply(req.Req)
			r := <-done
			var remote *RemoteError
			if tt.wantErr != errors.As(r.err, &remote) {
				t.Fatalf("err = %v, want remote error %v", r.err, tt.wantErr)
			}
			if string(r.body) != tt.want {
				t.Fatalf("body = %s, want %s", r.body, tt.want)
			}
		})
	}
}

func TestRPCCallFailsWhenConnectionEnds(t *testing.T) {
	t.Parallel()
	tr := newPipeTransport()
	rpc := NewRPC(tr, nil)
	done := make(chan error, 1)
	go func() { done <- rpc.Run(context.Background()) }()
	callErr := make(chan error, 1)
	go func() {
		_, err := rpc.Call(context.Background(), protocol.ProxyExtHostExtensionService, "$startExtensionHost", nil, false)
		callErr <- err
	}()
	tr.next(t)
	close(tr.in)
	if err := <-done; err != nil {
		t.Fatalf("Run = %v", err)
	}
	if err := <-callErr; !errors.Is(err, ErrRPCClosed) {
		t.Fatalf("Call = %v, want ErrRPCClosed", err)
	}
}
