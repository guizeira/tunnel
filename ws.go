package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"nhooyr.io/websocket"
)

const (
	maxMessageSize = 4 << 20   // 4 MB per WS message (= max req/resp body)
	tunnelIdleTTL  = 10 * time.Minute
	pingInterval   = 25 * time.Second

	// DoS caps: an open WS keeps a Tunnel alive (~44 KB) for the idle TTL.
	maxTunnelsPerIP = 10                // rolling 1 h window
	maxTunnelsTotal = 1000              // global registry ceiling
	wsRateWindow    = 1 * time.Hour
)

var wsLimit = newWSLimiter(maxTunnelsPerIP, wsRateWindow)

// handleWS upgrades an incoming connection, registers a new tunnel, and
// shuttles messages between the client's socket and the registry.
func (s *server) handleWS(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !wsLimit.Allow(ip) {
		http.Error(w, "too many tunnels from this IP (max "+itoa(maxTunnelsPerIP)+"/h)", http.StatusTooManyRequests)
		return
	}
	if s.reg.count() >= maxTunnelsTotal {
		http.Error(w, "server at tunnel capacity, try again later", http.StatusServiceUnavailable)
		return
	}

	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // CF/Traefik strip Origin; path and TLS already gate it
		CompressionMode:    websocket.CompressionDisabled,
	})
	if err != nil {
		return
	}
	c.SetReadLimit(maxMessageSize)

	t, err := s.reg.add()
	if err != nil {
		c.Close(websocket.StatusInternalError, "cannot allocate tunnel")
		return
	}
	defer s.reg.remove(t.ID)

	log.Printf("tunnel open id=%s remote=%s", t.ID, clientIP(r))

	welcome := Welcome{
		Type: MsgWelcome,
		ID:   t.ID,
		URL:  s.baseURL + "/t/" + t.ID + "/",
		TTL:  int(tunnelIdleTTL.Seconds()),
	}
	if err := writeJSON(c, welcome); err != nil {
		c.Close(websocket.StatusInternalError, "welcome failed")
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// writer loop
	go func() {
		ping := time.NewTicker(pingInterval)
		defer ping.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-t.outbound:
				if !ok {
					return
				}
				wctx, wcancel := context.WithTimeout(ctx, 10*time.Second)
				err := c.Write(wctx, websocket.MessageText, msg)
				wcancel()
				if err != nil {
					cancel()
					return
				}
			case <-ping.C:
				pctx, pcancel := context.WithTimeout(ctx, 5*time.Second)
				err := c.Ping(pctx)
				pcancel()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()

	// reader loop: idle close after tunnelIdleTTL
	for {
		rctx, rcancel := context.WithTimeout(ctx, tunnelIdleTTL)
		_, data, err := c.Read(rctx)
		rcancel()
		if err != nil {
			log.Printf("tunnel close id=%s err=%v", t.ID, err)
			c.Close(websocket.StatusNormalClosure, "")
			return
		}

		// Peek at the type without full typed decode.
		var head struct {
			Type MsgType `json:"type"`
		}
		if err := json.Unmarshal(data, &head); err != nil {
			continue
		}
		switch head.Type {
		case MsgResponse:
			var rr Response
			if err := json.Unmarshal(data, &rr); err == nil {
				t.deliverResponse(&rr)
			}
		case MsgError:
			var ee Error
			if err := json.Unmarshal(data, &ee); err == nil {
				t.deliverError(&ee)
			}
		}
	}
}

func writeJSON(c *websocket.Conn, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return c.Write(ctx, websocket.MessageText, data)
}
