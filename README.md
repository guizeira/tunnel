# Tunnel

Expõe uma porta local pra internet por uma URL pública: faz parte da [suíte GFONSECA Apps](https://apps.gfonseca.site).

Live em [tunnel.gfonseca.site](https://tunnel.gfonseca.site).

## Como usar

1. Baixa o binário do teu sistema em `/dl/tunnel-<os>-<arch>` na página.
2. `chmod +x tunnel-linux-amd64 && ./tunnel-linux-amd64 3000`
3. Usa a URL que apareceu — qualquer request nela é encaminhado via WebSocket pra `http://127.0.0.1:3000/`.

Flags:
- `-host <host>` → outro host local (default `127.0.0.1`).
- `-v` → loga cada request.
- `-server wss://...` → outro servidor (default `wss://tunnel.gfonseca.site/_ws`).

## Arquitetura

- **Server** (`main.go`, `ws.go`, `proxy.go`, `registry.go`): Go stdlib HTTP + [nhooyr.io/websocket](https://github.com/nhooyr/websocket). Guarda registry em memória, sem storage.
- **Client** (`client/`): Go estático, cross-compila pra 5 OS/arch, servido direto pelo próprio server em `/dl/`.
- **Protocolo**: JSON por WS, 4 tipos de mensagem — `welcome`, `request`, `response`, `error`.

Limites:
- 4 MB por request/response body.
- Timeout de 55 s por request (CF idle = 100 s).
- TTL ocioso do túnel: 10 min — pings de keepalive a cada 25 s.
- Sem suporte a WebSocket/SSE no payload (ainda).

## Deploy

Container Docker atrás do Traefik na VPS, IP fixo `172.25.0.180` na rede `prod_app_network`.

```bash
cd /root/prod/tunnel
docker compose up -d --build
```

## Licença

MIT. Veja [LICENSE](LICENSE).
