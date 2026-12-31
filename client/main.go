package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"nhooyr.io/websocket"
)

const (
	defaultServer = "wss://tunnel.gfonseca.site/_ws"
	maxBody       = 4 << 20
)

func main() {
	var (
		server  = flag.String("server", envOr("TUNNEL_SERVER", defaultServer), "tunnel WebSocket URL")
		host    = flag.String("host", "127.0.0.1", "local host to forward to")
		verbose = flag.Bool("v", false, "log every request")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `tunnel — exposes a local port through tunnel.gfonseca.site

usage:
  tunnel <port>              forward to 127.0.0.1:<port>
  tunnel -host <host> <port> forward to <host>:<port>
  tunnel -v <port>           log each request

flags:
`)
		flag.PrintDefaults()
	}
	flag.Parse()

	args := flag.Args()
	if len(args) != 1 {
		flag.Usage()
		os.Exit(2)
	}
	port := args[0]
	// basic sanity
	if _, err := fmt.Sscanf(port, "%d", new(int)); err != nil {
		fmt.Fprintf(os.Stderr, "invalid port: %s\n", port)
		os.Exit(2)
	}
	target := fmt.Sprintf("http://%s:%s", *host, port)

	ctx, cancel := context.WithCancel(context.Background())
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-sig; cancel() }()

	backoff := 2 * time.Second
	for ctx.Err() == nil {
		err := runSession(ctx, *server, target, *verbose)
		if ctx.Err() != nil {
			break
		}
		fmt.Fprintf(os.Stderr, "\ndesconectado: %v — reconectando em %s...\n", err, backoff)
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func runSession(ctx context.Context, server, target string, verbose bool) error {
	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	c, _, err := websocket.Dial(dialCtx, server, &websocket.DialOptions{
		HTTPHeader: http.Header{"User-Agent": []string{"tunnel-client/1"}},
	})
	if err != nil {
		return err
	}
	c.SetReadLimit(maxBody)
	defer c.Close(websocket.StatusNormalClosure, "")

	// Welcome
	_, raw, err := c.Read(ctx)
	if err != nil {
		return fmt.Errorf("welcome read: %w", err)
	}
	var w Welcome
	if err := json.Unmarshal(raw, &w); err != nil || w.Type != MsgWelcome {
		return fmt.Errorf("bad welcome: %s", string(raw))
	}

	fmt.Printf("\n  tunnel ativo\n\n")
	fmt.Printf("  URL pública:    %s\n", w.URL)
	fmt.Printf("  encaminhando →  %s\n", target)
	fmt.Printf("\n  Ctrl-C pra fechar\n\n")

	// writer serializes writes to the WS
	var writeMu sync.Mutex
	writeMsg := func(ctx context.Context, data []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return c.Write(wctx, websocket.MessageText, data)
	}

	httpc := &http.Client{Timeout: 50 * time.Second}

	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			return err
		}
		var head struct {
			Type MsgType `json:"type"`
		}
		if err := json.Unmarshal(data, &head); err != nil || head.Type != MsgRequest {
			continue
		}
		var req Request
		if err := json.Unmarshal(data, &req); err != nil {
			continue
		}
		go handleRequest(ctx, httpc, target, req, writeMsg, verbose)
	}
}

func handleRequest(ctx context.Context, httpc *http.Client, target string, req Request, writeMsg func(context.Context, []byte) error, verbose bool) {
	u, err := url.Parse(target + req.Path)
	if err != nil {
		sendError(ctx, writeMsg, req.ReqID, "bad path: "+err.Error())
		return
	}
	if req.Query != "" {
		u.RawQuery = req.Query
	}

	start := time.Now()
	hreq, err := http.NewRequestWithContext(ctx, req.Method, u.String(), bytes.NewReader(req.Body))
	if err != nil {
		sendError(ctx, writeMsg, req.ReqID, err.Error())
		return
	}
	for k, vv := range req.Headers {
		// drop our own forwarding headers from being echoed back as if the
		// local server set them
		if strings.EqualFold(k, "Content-Length") || strings.EqualFold(k, "Host") {
			continue
		}
		for _, v := range vv {
			hreq.Header.Add(k, v)
		}
	}
	// Set a sensible Host so the local server routes by vhost if it wants
	hreq.Host = strings.TrimPrefix(target, "http://")

	resp, err := httpc.Do(hreq)
	if err != nil {
		sendError(ctx, writeMsg, req.ReqID, "local request failed: "+err.Error())
		if verbose {
			fmt.Fprintf(os.Stderr, "  %s %s → ERRO: %v\n", req.Method, req.Path, err)
		}
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		sendError(ctx, writeMsg, req.ReqID, "read body: "+err.Error())
		return
	}
	out := Response{
		Type:    MsgResponse,
		ReqID:   req.ReqID,
		Status:  resp.StatusCode,
		Headers: resp.Header,
		Body:    body,
	}
	data, err := json.Marshal(out)
	if err != nil {
		sendError(ctx, writeMsg, req.ReqID, "marshal: "+err.Error())
		return
	}
	if err := writeMsg(ctx, data); err != nil {
		return
	}
	if verbose {
		fmt.Printf("  %s %s → %d (%s, %dB)\n", req.Method, req.Path, resp.StatusCode, time.Since(start).Truncate(time.Millisecond), len(body))
	}
}

func sendError(ctx context.Context, writeMsg func(context.Context, []byte) error, reqID, msg string) {
	data, _ := json.Marshal(Error{Type: MsgError, ReqID: reqID, Message: msg})
	_ = writeMsg(ctx, data)
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
