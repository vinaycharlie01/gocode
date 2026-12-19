package exthost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/vinaycharlie01/gocode/internal/adapters/outbound/exthost/protocol"
)

// Request is one call from the host to a main-thread actor.
type Request struct {
	Proxy  protocol.ProxyID
	Method string
	// Args is the JSON array of a JSON-args request.
	Args json.RawMessage
	// Mixed holds the arguments of a mixed-args request (VSBuffers and
	// undefined among them).
	Mixed []protocol.MixedArg
}

// Handler answers a request. A nil result is ReplyOKEmpty (undefined); any
// other value is sent as JSON. ctx is cancelled when the host cancels a
// request that carries a cancellation token, or when the connection ends.
type Handler func(ctx context.Context, req Request) (any, error)

// Transport is the message channel RPC runs over: a Host after its
// handshake.
type Transport interface {
	Messages() <-chan []byte
	Send(msg []byte) error
}

// RemoteError is a ReplyErrError from the host: an Error the host serialized
// with transformErrorForSerialization, or another thrown value.
type RemoteError struct {
	Name    string          `json:"name"`
	Message string          `json:"message"`
	Stack   string          `json:"stack"`
	Raw     json.RawMessage `json:"-"`
}

func (e *RemoteError) Error() string {
	if e.Name == "" && e.Message == "" {
		return "extension host error: " + string(e.Raw)
	}
	return fmt.Sprintf("extension host %s: %s", e.Name, e.Message)
}

// ErrRPCClosed is returned by Call when the connection ends before a reply.
var ErrRPCClosed = errors.New("rpc: connection closed")

type reply struct {
	msg protocol.Message
	err error
}

// RPC is rpcProtocol.ts RPCProtocol on the main side: it routes the host's
// requests to registered actors and matches the host's replies to Call.
type RPC struct {
	transport Transport
	logger    *slog.Logger

	mu        sync.Mutex
	handlers  map[protocol.ProxyID]map[string]Handler
	lastReqID uint32
	pending   map[uint32]chan reply
	cancels   map[uint32]context.CancelFunc
	closed    bool
}

// NewRPC returns an RPC over transport. Register actors with Handle, then
// call Run.
func NewRPC(transport Transport, logger *slog.Logger) *RPC {
	if logger == nil {
		logger = slog.Default()
	}
	return &RPC{
		transport: transport,
		logger:    logger,
		handlers:  map[protocol.ProxyID]map[string]Handler{},
		pending:   map[uint32]chan reply{},
		cancels:   map[uint32]context.CancelFunc{},
	}
}

// Handle registers h for proxy.method.
func (r *RPC) Handle(proxy protocol.ProxyID, method string, h Handler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.handlers[proxy] == nil {
		r.handlers[proxy] = map[string]Handler{}
	}
	r.handlers[proxy][method] = h
}

// Run reads messages until the transport closes or ctx is done. Handlers run
// on their own goroutines, which end before Run returns.
func (r *RPC) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	defer wg.Wait()
	defer r.close()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case raw, ok := <-r.transport.Messages():
			if !ok {
				return nil
			}
			msg, err := protocol.Decode(raw)
			if err != nil {
				// _receiveOneMessage: "received unexpected message".
				r.logger.Error("received unexpected message", "error", err)
				continue
			}
			r.receive(ctx, &wg, msg)
		}
	}
}

func (r *RPC) receive(ctx context.Context, wg *sync.WaitGroup, msg protocol.Message) {
	switch msg.Type {
	case protocol.RequestJSONArgs, protocol.RequestJSONArgsWithCancellation,
		protocol.RequestMixedArgs, protocol.RequestMixedArgsWithCancellation:
		r.receiveRequest(ctx, wg, msg)
	case protocol.Acknowledged:
		// The responsive state of _onDidReceiveAcknowledge is not tracked yet.
	case protocol.Cancel:
		r.mu.Lock()
		cancel := r.cancels[msg.Req]
		delete(r.cancels, msg.Req)
		r.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	case protocol.ReplyOKEmpty, protocol.ReplyOKJSON, protocol.ReplyOKJSONWithBuffers, protocol.ReplyOKVSBuffer:
		r.resolve(msg.Req, reply{msg: msg})
	case protocol.ReplyErrError:
		r.resolve(msg.Req, reply{err: remoteError(msg.Body)})
	case protocol.ReplyErrEmpty:
		r.resolve(msg.Req, reply{err: &RemoteError{}})
	default:
		r.logger.Error("received unexpected message", "type", msg.Type)
	}
}

func (r *RPC) receiveRequest(ctx context.Context, wg *sync.WaitGroup, msg protocol.Message) {
	cancellable := msg.Type == protocol.RequestJSONArgsWithCancellation || msg.Type == protocol.RequestMixedArgsWithCancellation
	reqCtx, cancel := context.WithCancel(ctx)
	r.mu.Lock()
	h := r.handlers[protocol.ProxyID(msg.RPCID)][msg.Method]
	if cancellable {
		r.cancels[msg.Req] = cancel
	}
	r.mu.Unlock()

	// _receiveRequest acknowledges every request before it runs.
	r.send(protocol.EncodeAcknowledged(msg.Req))

	req := Request{Proxy: protocol.ProxyID(msg.RPCID), Method: msg.Method, Args: msg.Args, Mixed: msg.MixedArgs}
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer cancel()
		result, err := r.invoke(reqCtx, h, req)
		r.mu.Lock()
		delete(r.cancels, msg.Req)
		r.mu.Unlock()
		if err != nil {
			r.send(protocol.EncodeReplyErr(msg.Req, serializeError(err)))
			return
		}
		if result == nil {
			r.send(protocol.EncodeReplyOKEmpty(msg.Req))
			return
		}
		body, err := json.Marshal(result)
		if err != nil {
			r.send(protocol.EncodeReplyErr(msg.Req, serializeError(fmt.Errorf("encode reply of %s.%s: %w", proxyName(req.Proxy), req.Method, err))))
			return
		}
		r.send(protocol.EncodeReplyOKJSON(msg.Req, body))
	}()
}

// invoke is _doInvokeHandler, with its "Unknown actor" and "Unknown method"
// errors.
func (r *RPC) invoke(ctx context.Context, h Handler, req Request) (any, error) {
	if h == nil {
		r.logger.Debug("no handler for extension host request", "actor", proxyName(req.Proxy), "method", req.Method, "args", string(req.Args))
		r.mu.Lock()
		_, known := r.handlers[req.Proxy]
		r.mu.Unlock()
		if !known {
			return nil, errors.New("Unknown actor " + proxyName(req.Proxy))
		}
		return nil, errors.New("Unknown method " + req.Method + " on actor " + proxyName(req.Proxy))
	}
	return h(ctx, req)
}

// Call is _remoteCall: a request to an ExtHost actor, waiting for its
// reply. A cancellable call sends Cancel when ctx is done. The reply's JSON
// body is returned; ReplyOKEmpty returns nil.
func (r *RPC) Call(ctx context.Context, proxy protocol.ProxyID, method string, args []any, cancellable bool) (json.RawMessage, error) {
	if args == nil {
		args = []any{}
	}
	encoded, err := json.Marshal(args)
	if err != nil {
		return nil, fmt.Errorf("encode arguments of %s.%s: %w", proxyName(proxy), method, err)
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil, ErrRPCClosed
	}
	r.lastReqID++
	id := r.lastReqID
	ch := make(chan reply, 1)
	r.pending[id] = ch
	r.mu.Unlock()

	msg, err := protocol.EncodeRequestJSON(id, uint8(proxy), method, encoded, cancellable)
	if err != nil {
		r.drop(id)
		return nil, fmt.Errorf("encode %s.%s: %w", proxyName(proxy), method, err)
	}
	if err := r.transport.Send(msg); err != nil {
		r.drop(id)
		return nil, fmt.Errorf("call %s.%s: %w", proxyName(proxy), method, err)
	}
	select {
	case rep := <-ch:
		if rep.err != nil {
			return nil, fmt.Errorf("%s.%s: %w", proxyName(proxy), method, rep.err)
		}
		if rep.msg.Type == protocol.ReplyOKEmpty {
			return nil, nil
		}
		return rep.msg.Body, nil
	case <-ctx.Done():
		r.drop(id)
		if cancellable {
			r.send(protocol.EncodeCancel(id))
		}
		return nil, fmt.Errorf("%s.%s: %w", proxyName(proxy), method, ctx.Err())
	}
}

func (r *RPC) resolve(id uint32, rep reply) {
	r.mu.Lock()
	ch, ok := r.pending[id]
	delete(r.pending, id)
	r.mu.Unlock()
	if ok {
		ch <- rep
	}
}

func (r *RPC) drop(id uint32) {
	r.mu.Lock()
	delete(r.pending, id)
	r.mu.Unlock()
}

func (r *RPC) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	for id, ch := range r.pending {
		ch <- reply{err: ErrRPCClosed}
		delete(r.pending, id)
	}
}

func (r *RPC) send(msg []byte) {
	if err := r.transport.Send(msg); err != nil {
		r.logger.Debug("rpc message not sent", "error", err)
	}
}

// serializeError is transformErrorForSerialization for a Go error.
func serializeError(err error) []byte {
	body, encErr := json.Marshal(map[string]any{"$isError": true, "name": "Error", "message": err.Error(), "stack": ""})
	if encErr != nil {
		return []byte(`{"$isError":true,"name":"Error","message":"unserializable error"}`)
	}
	return body
}

// remoteError is _receiveReplyErr: an object with $isError becomes an Error,
// any other value is kept as it is.
func remoteError(body []byte) error {
	var e struct {
		IsError bool   `json:"$isError"`
		Name    string `json:"name"`
		Message string `json:"message"`
		Stack   string `json:"stack"`
	}
	if err := json.Unmarshal(body, &e); err != nil || !e.IsError {
		return &RemoteError{Raw: append(json.RawMessage(nil), body...)}
	}
	return &RemoteError{Name: e.Name, Message: e.Message, Stack: e.Stack, Raw: append(json.RawMessage(nil), body...)}
}

func proxyName(p protocol.ProxyID) string {
	if name, ok := protocol.ProxyIdentifiers[p]; ok {
		return name
	}
	return fmt.Sprintf("ProxyID(%d)", p)
}

// Notify is a _remoteCall whose reply nobody awaits, as main does for the
// void methods of an ExtHost shape. The reply is dropped when it arrives.
func (r *RPC) Notify(proxy protocol.ProxyID, method string, args ...any) error {
	if args == nil {
		args = []any{}
	}
	encoded, err := json.Marshal(args)
	if err != nil {
		return fmt.Errorf("encode arguments of %s.%s: %w", proxyName(proxy), method, err)
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return ErrRPCClosed
	}
	r.lastReqID++
	id := r.lastReqID
	r.pending[id] = make(chan reply, 1)
	r.mu.Unlock()
	msg, err := protocol.EncodeRequestJSON(id, uint8(proxy), method, encoded, false)
	if err != nil {
		r.drop(id)
		return fmt.Errorf("encode %s.%s: %w", proxyName(proxy), method, err)
	}
	if err := r.transport.Send(msg); err != nil {
		r.drop(id)
		return fmt.Errorf("notify %s.%s: %w", proxyName(proxy), method, err)
	}
	return nil
}
