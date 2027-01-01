# Stage 1: Build React + Vite frontend
FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: Build single pure-Go static binary with embedded frontend (no CGO)
FROM golang:1.26-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist
ARG TARGETOS=linux
ARG TARGETARCH=arm64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/homelab-netmap ./cmd/server

# Stage 3: Minimal runtime image for Armbian STB (ARM64) & AMD64
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata iputils putty openssh-client

WORKDIR /app
COPY --from=go-builder /out/homelab-netmap /app/homelab-netmap
COPY config/topology.example.yaml /app/config/topology.example.yaml

RUN mkdir -p /app/data

EXPOSE 8080
ENV PORT=8080 \
    TOPOLOGY_PATH=/app/config/topology.yaml \
    SQLITE_PATH=/app/data/audit.db

CMD ["/app/homelab-netmap"]
