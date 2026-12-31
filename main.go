package main

import (
	"context"
	"embed"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

//go:embed templates/*.html
var tmplFS embed.FS

//go:embed static/*
var staticFS embed.FS

type server struct {
	reg       *Registry
	baseURL   string
	tmpl      *template.Template
	startedAt time.Time
}

func main() {
	addr := envOr("ADDR", ":8080")
	base := envOr("BASE_URL", "https://tunnel.gfonseca.site")

	tmpl, err := template.ParseFS(tmplFS, "templates/*.html")
	if err != nil {
		log.Fatalf("parse templates: %v", err)
	}

	s := &server{
		reg:       newRegistry(),
		baseURL:   strings.TrimRight(base, "/"),
		tmpl:      tmpl,
		startedAt: time.Now(),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/_ws", s.handleWS)
	mux.HandleFunc("/t/", s.handleProxy)
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/dl/", s.handleDownload)
	mux.Handle("/static/", http.FileServer(http.FS(staticFS)))

	srv := &http.Server{
		Addr:              addr,
		Handler:           withBaseHeaders(mux),
		ReadHeaderTimeout: 10 * time.Second,
		// NOTE: no ReadTimeout — WS upgrades reuse the TCP conn.
		WriteTimeout: 0,
		IdleTimeout:  15 * time.Minute,
	}

	go func() {
		log.Printf("tunnel listening on %s (base=%s)", addr, s.baseURL)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Printf("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data := map[string]any{
		"BaseURL":      s.baseURL,
		"ActiveCount":  s.reg.count(),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if err := s.tmpl.ExecuteTemplate(w, "index.html", data); err != nil {
		log.Printf("tmpl: %v", err)
	}
}

func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte("ok " + itoa(s.reg.count()) + " tunnels\n"))
}

// handleDownload serves the pre-built client binaries baked into the image at
// /releases/. Paths are flat: /dl/tunnel-linux-amd64 etc.
func (s *server) handleDownload(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/dl/")
	if strings.ContainsAny(name, "/\\") || name == "" {
		http.NotFound(w, r)
		return
	}
	path := "/app/releases/" + name
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeContent(w, r, name, st.ModTime(), f)
}

// withBaseHeaders sets security headers on every response.
func withBaseHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "geolocation=(), camera=(), microphone=(), payment=()")
		h.Set("X-Frame-Options", "DENY")
		// Tunnelled traffic (/t/ and the download endpoint) must not get the
		// restrictive CSP — those payloads are external.
		if !strings.HasPrefix(r.URL.Path, "/t/") && !strings.HasPrefix(r.URL.Path, "/dl/") {
			h.Set("Content-Security-Policy",
				"default-src 'self'; style-src 'self'; script-src 'self'; font-src 'self'; img-src 'self' data:; connect-src 'self' wss://tunnel.gfonseca.site; base-uri 'self'; frame-ancestors 'none'; form-action 'self'")
		}
		// Static assets cache aggressively; HTML is no-cache (set above).
		if strings.HasPrefix(r.URL.Path, "/static/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("CF-Connecting-IP"); xff != "" {
		return xff
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.IndexByte(xff, ','); i > 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
