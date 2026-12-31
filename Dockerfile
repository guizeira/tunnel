# syntax=docker/dockerfile:1

# ---- server builder ----
FROM golang:1.27-alpine AS server-build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/tunnel ./

# ---- client builder ----
FROM golang:1.27-alpine AS client-build
WORKDIR /src/client
COPY client/go.mod client/go.sum* ./
RUN go mod download
COPY client/ ./
# 5 OS/arch combos — each ~5 MB compressed.
RUN mkdir -p /out/releases && \
    CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/releases/tunnel-linux-amd64        ./ && \
    CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /out/releases/tunnel-linux-arm64        ./ && \
    CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/releases/tunnel-darwin-amd64       ./ && \
    CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /out/releases/tunnel-darwin-arm64       ./ && \
    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/releases/tunnel-windows-amd64.exe  ./

# ---- runtime ----
FROM alpine:3.25
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S tunnel && adduser -S -G tunnel tunnel
WORKDIR /app
COPY --from=server-build /out/tunnel /app/tunnel
COPY --from=client-build /out/releases /app/releases
USER tunnel
EXPOSE 8080
ENV ADDR=:8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD wget -qO- http://localhost:8080/healthz || exit 1
ENTRYPOINT ["/app/tunnel"]
