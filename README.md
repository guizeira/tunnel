<div align="center">

# GFONSECA Tunnel

**A public front for your local backend.**

A public HTTPS URL that forwards straight to `localhost:3000`. Stripe, GitHub, OAuth providers — anything that needs to call you from outside — just works, with no DNS, no port forwarding, no SSH tunnel.

[**Open tunnel.gfonseca.site**](https://tunnel.gfonseca.site)

[![CI](https://github.com/guizeira/tunnel/actions/workflows/ci.yml/badge.svg)](https://github.com/guizeira/tunnel/actions/workflows/ci.yml)
[![Security](https://github.com/guizeira/tunnel/actions/workflows/security.yml/badge.svg)](https://github.com/guizeira/tunnel/actions/workflows/security.yml)

</div>

## Why

You're writing a Stripe webhook handler. The code runs on your laptop. Stripe lives on the internet. The gap between them is the whole reason "ngrok" is a word.

Tunnel closes that gap in three steps: download a 5 MB binary, run `./tunnel 3000`, paste the URL you're given into Stripe. Every request that hits the public URL rides a WebSocket down to your laptop, your code answers, and the response flies back out the same wire. From Stripe's point of view you're just another HTTPS endpoint.

## When to use it

| Use it for | What you'd do otherwise |
|---|---|
| Debugging a webhook (Stripe, GitHub, Shopify) against your local handler | Push to staging, tail logs, repeat |
| Receiving an OAuth callback on `https://...` during dev | Fake certs, `/etc/hosts`, headaches |
| Showing a work-in-progress prototype to a client | Deploy, share-screen, or sideload |
| Hitting a local API from your phone under test | Find the LAN IP, fight CORS, pray |

For **inspecting** webhooks without having to run a local handler, see [Hook](https://hook.gfonseca.site). The two are complements: Hook shows you the payload, Tunnel lets your code answer it.

## Get started

```bash
# 1. Download the binary for your OS/arch
curl -LO https://tunnel.gfonseca.site/dl/tunnel-linux-amd64
chmod +x tunnel-linux-amd64

# 2. Point it at your local port
./tunnel-linux-amd64 3000
```

You'll see something like:

```
  tunnel active

  public URL:     https://tunnel.gfonseca.site/t/abc123def456/
  forwarding →    http://127.0.0.1:3000

  Ctrl-C to close
```

Give that URL to whoever needs to reach you. Every request shows up with the real `X-Forwarded-For`, `X-Forwarded-Host` and `X-Tunnel-Id` so your local server sees who's calling.

### Flags

| Flag | Default | What it does |
|---|---|---|
| `-host` | `127.0.0.1` | Forward to a different local host |
| `-v` | off | Log every request (`GET /foo → 200 (12ms, 420B)`) |
| `-server` | `wss://tunnel.gfonseca.site/_ws` | Point at a different Tunnel server |

### Downloads

Five static binaries, built by the same CI that builds the server. Pick the one matching your machine:

| OS / arch | File |
|---|---|
| Linux amd64 | [`tunnel-linux-amd64`](https://tunnel.gfonseca.site/dl/tunnel-linux-amd64) |
| Linux arm64 | [`tunnel-linux-arm64`](https://tunnel.gfonseca.site/dl/tunnel-linux-arm64) |
| macOS Intel | [`tunnel-darwin-amd64`](https://tunnel.gfonseca.site/dl/tunnel-darwin-amd64) |
| macOS Apple Silicon | [`tunnel-darwin-arm64`](https://tunnel.gfonseca.site/dl/tunnel-darwin-arm64) |
| Windows amd64 | [`tunnel-windows-amd64.exe`](https://tunnel.gfonseca.site/dl/tunnel-windows-amd64.exe) |

## How it works

```
 Stripe        Cloudflare        Traefik           Tunnel           your laptop
   │  HTTPS  ┌──▶    │  ┌────▶      │  ┌───WS────▶   │   ┌─HTTP───▶     │
   │ ──────▶ │       │  │           │  │              │   │
   │         ◀───────┘  ◀───────────┘  ◀─────WS─────  │   ◀────HTTP─────
```

- **Server** (`main.go`, `ws.go`, `proxy.go`, `registry.go`): Go stdlib HTTP + [nhooyr.io/websocket](https://github.com/nhooyr/websocket). Registry is in-memory — a restart drops every active tunnel, and the client reconnects with a new ID.
- **Client** (`client/`): single static Go binary, cross-compiled for 5 OS/arch combos, served by the server at `/dl/`.
- **Wire protocol**: JSON over WebSocket — four message types: `welcome`, `request`, `response`, `error`.

### Limits

- **4 MB** per request/response body
- **55 s** per request (Cloudflare idle is ~100 s, so this leaves a safe margin)
- **10 min** idle TTL on the tunnel; 25 s ping to keep the socket warm
- **No WebSocket/SSE in the forwarded payload yet** — bodies are buffered

### What it's not

- A production front. There's no SLA, no authentication, no custom subdomain. For serious use, look at Cloudflare Tunnel, Tailscale Funnel, or a real deploy.
- An inspector. If you want to *see* the request without writing a handler, use [Hook](https://hook.gfonseca.site).

## Run it yourself

```bash
docker compose up -d
```

Requires the external network `prod_app_network` and a `.env` with `DOMAIN` set. The server binary and all five client binaries are built in the same multi-stage `Dockerfile`.

## Project layout

```
tunnel/
├── main.go           # HTTP routing, static, downloads, security headers
├── ws.go             # WebSocket handshake + reader/writer loops
├── proxy.go          # Public /t/{id}/* → WebSocket forwarder
├── registry.go       # Process-wide map of id → connected client
├── protocol.go       # Shared wire types (mirrored in client/)
├── client/           # Standalone Go module for the user-facing binary
│   ├── main.go
│   └── protocol.go
├── templates/
│   └── index.html    # Landing page
├── static/
│   ├── style.css
│   ├── theme.js
│   └── fonts/
├── Dockerfile        # Multi-stage: server + 5 client binaries
└── docker-compose.yml
```

## Part of the suite

Shares the design system with [Pastebin](https://paste.gfonseca.site), [Security Dashboard](https://security.gfonseca.site), [Password](https://password.gfonseca.site) and [Hook](https://hook.gfonseca.site) — all listed at [apps.gfonseca.site](https://apps.gfonseca.site).

## License

[MIT](LICENSE).

---

Made by [Guilherme Fonseca](https://gfonseca.site).
