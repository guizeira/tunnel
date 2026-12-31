package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	proxyTimeout     = 55 * time.Second // CF idle is ~100s, give margin
	maxRequestBody   = 4 << 20          // 4 MB
	hopByHopHeaders  = "Connection,Keep-Alive,Proxy-Authenticate,Proxy-Authorization,Te,Trailers,Transfer-Encoding,Upgrade,Proxy-Connection"
	publicPathPrefix = "/t/"
)

// handleProxy serves /t/<id>/<...>: forwards the request to the matching
// WebSocket client and writes back whatever it returns.
func (s *server) handleProxy(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, publicPathPrefix)
	i := strings.IndexByte(path, '/')
	id := path
	sub := "/"
	if i >= 0 {
		id = path[:i]
		sub = path[i:]
	}
	if id == "" {
		http.NotFound(w, r)
		return
	}

	t := s.reg.get(id)
	if t == nil {
		writeHTMLError(w, http.StatusNotFound, "tunnel não encontrado",
			"Esse ID não existe ou o cliente foi desconectado. Rode o cliente de novo pra ganhar uma URL nova.")
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err != nil {
		http.Error(w, "request body too large (max 4 MB)", http.StatusRequestEntityTooLarge)
		return
	}

	headers := stripHopByHop(r.Header.Clone())
	// Expose the real client IP so the user's local server sees who called.
	headers.Set("X-Forwarded-For", clientIP(r))
	headers.Set("X-Forwarded-Proto", "https")
	headers.Set("X-Forwarded-Host", r.Host)
	headers.Set("X-Tunnel-Id", id)

	reqID, err := newReqID()
	if err != nil {
		http.Error(w, "internal", http.StatusInternalServerError)
		return
	}

	slot, err := t.reserve(reqID)
	if err != nil {
		writeHTMLError(w, http.StatusGone, "tunnel fechado", "O cliente desconectou enquanto a requisição chegava.")
		return
	}
	defer t.finish(reqID)

	msg := Request{
		Type:    MsgRequest,
		ReqID:   reqID,
		Method:  r.Method,
		Path:    sub,
		Query:   r.URL.RawQuery,
		Headers: headers,
		Body:    body,
	}
	data, err := json.Marshal(msg)
	if err != nil {
		http.Error(w, "marshal", http.StatusInternalServerError)
		return
	}

	// Push to writer loop (or fail if its queue is full / tunnel going down).
	select {
	case t.outbound <- data:
	case <-time.After(5 * time.Second):
		writeHTMLError(w, http.StatusBadGateway, "cliente ocupado", "O cliente do tunnel não está lendo mensagens.")
		return
	}

	select {
	case resp := <-slot.resp:
		writeResponse(w, resp)
	case errMsg := <-slot.err:
		writeHTMLError(w, http.StatusBadGateway, "erro no cliente", errMsg)
	case <-time.After(proxyTimeout):
		writeHTMLError(w, http.StatusGatewayTimeout, "timeout",
			"O cliente não respondeu em "+proxyTimeout.String()+". Confere se o teu servidor local tá no ar.")
	case <-r.Context().Done():
		return
	}
}

func writeResponse(w http.ResponseWriter, r *Response) {
	dst := w.Header()
	for k, vv := range r.Headers {
		// hop-by-hop still needs filtering on the way out.
		if isHopByHop(k) {
			continue
		}
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
	if r.Status == 0 {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	w.WriteHeader(r.Status)
	if len(r.Body) > 0 {
		_, _ = w.Write(r.Body)
	}
}

func stripHopByHop(h http.Header) http.Header {
	for _, name := range strings.Split(hopByHopHeaders, ",") {
		h.Del(name)
	}
	// Drop Host — it means the public hostname, not the local one.
	h.Del("Host")
	return h
}

func isHopByHop(name string) bool {
	for _, h := range strings.Split(hopByHopHeaders, ",") {
		if strings.EqualFold(name, h) {
			return true
		}
	}
	return false
}

func newReqID() (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func writeHTMLError(w http.ResponseWriter, status int, title, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(title + "\n\n" + msg + "\n"))
}
