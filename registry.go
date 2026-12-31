package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// pending is the slot a public HTTP handler parks on while it waits for the
// client's response (or an error, or a timeout).
type pending struct {
	resp chan *Response
	err  chan string // non-protocol error message
}

// Tunnel is the server-side state for one connected client.
type Tunnel struct {
	ID       string
	outbound chan []byte // marshalled messages for the client's writer loop

	mu       sync.Mutex
	pending  map[string]*pending
	closed   bool
	lastSeen time.Time
}

func newTunnel(id string) *Tunnel {
	return &Tunnel{
		ID:       id,
		outbound: make(chan []byte, 32),
		pending:  make(map[string]*pending),
		lastSeen: time.Now(),
	}
}

// reserve registers a pending slot for the given request id. The returned
// channels unblock when the client answers (`resp`) or when the forwarder
// aborts the request (`err`). Callers must always call finish(reqID) when
// done, even on timeout.
func (t *Tunnel) reserve(reqID string) (*pending, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil, errors.New("tunnel closed")
	}
	p := &pending{resp: make(chan *Response, 1), err: make(chan string, 1)}
	t.pending[reqID] = p
	return p, nil
}

func (t *Tunnel) finish(reqID string) {
	t.mu.Lock()
	delete(t.pending, reqID)
	t.mu.Unlock()
}

func (t *Tunnel) deliverResponse(r *Response) {
	t.mu.Lock()
	p := t.pending[r.ReqID]
	t.lastSeen = time.Now()
	t.mu.Unlock()
	if p == nil {
		return
	}
	select {
	case p.resp <- r:
	default:
	}
}

func (t *Tunnel) deliverError(e *Error) {
	t.mu.Lock()
	p := t.pending[e.ReqID]
	t.lastSeen = time.Now()
	t.mu.Unlock()
	if p == nil {
		return
	}
	select {
	case p.err <- e.Message:
	default:
	}
}

// close drops the tunnel, waking any pending requests with "tunnel closed".
func (t *Tunnel) close() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	for _, p := range t.pending {
		select {
		case p.err <- "tunnel closed":
		default:
		}
	}
	t.pending = nil
	t.mu.Unlock()
}

// Registry is the process-wide map of id → Tunnel.
type Registry struct {
	mu      sync.RWMutex
	tunnels map[string]*Tunnel
}

func newRegistry() *Registry {
	return &Registry{tunnels: map[string]*Tunnel{}}
}

func (r *Registry) add() (*Tunnel, error) {
	id, err := newID()
	if err != nil {
		return nil, err
	}
	t := newTunnel(id)
	r.mu.Lock()
	r.tunnels[id] = t
	r.mu.Unlock()
	return t, nil
}

func (r *Registry) get(id string) *Tunnel {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.tunnels[id]
}

func (r *Registry) remove(id string) {
	r.mu.Lock()
	t := r.tunnels[id]
	delete(r.tunnels, id)
	r.mu.Unlock()
	if t != nil {
		t.close()
	}
}

func (r *Registry) count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.tunnels)
}

func newID() (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
