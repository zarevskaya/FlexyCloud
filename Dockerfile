# Étape 1 : Build du frontend React + TypeScript + Tailwind
FROM --platform=$BUILDPLATFORM node:22-alpine AS web-builder
WORKDIR /src/web

COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build

# Étape 2 : Build du binaire Go statique (pur Go, sans CGO)
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS go-builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY --from=web-builder /src/internal/api/dist ./internal/api/dist

ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags="-s -w" -o /out/cloud ./cmd/server

# Étape 3 : Image finale minimale et non-root (avec ClamAV CLI optionnel, 0 RAM au repos)
FROM alpine:3.23
RUN apk upgrade --no-cache \
 && apk add --no-cache ca-certificates tzdata clamav \
 && addgroup -g 1000 -S cloud \
 && adduser -u 1000 -S cloud -G cloud \
 && mkdir -p /data/storage /data/clamav \
 && chown -R 1000:1000 /data

COPY --from=go-builder /out/cloud /usr/local/bin/cloud

USER 1000:1000
WORKDIR /data
ENV DATA_DIR=/data \
    PORT=8080

EXPOSE 8080
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/usr/local/bin/cloud", "-healthcheck"]

ENTRYPOINT ["/usr/local/bin/cloud"]
