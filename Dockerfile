# ─────────────────────────────────────────────────────────────────────────────
# Stage 1: Build
# ─────────────────────────────────────────────────────────────────────────────
FROM golang:1.23.7-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /build

# Copy dependency files first to leverage Docker layer cache
COPY go.mod go.sum ./
RUN go mod download && go mod verify

# Copy the rest of the source
COPY . .

# Build a statically linked binary for the scratch image
# CGO_ENABLED=0 forces a pure-Go build
# ldflags:
#   -s -w    strip debug info (smaller binary)
#   -X       inject build-time version
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /artifact-store \
    ./cmd/artifact-store

# ─────────────────────────────────────────────────────────────────────────────
# Stage 2: Final — minimal scratch image
# ─────────────────────────────────────────────────────────────────────────────
FROM scratch AS final

# Pull in TLS certificates and timezone data from the builder
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# Copy the statically compiled binary
COPY --from=builder /artifact-store /artifact-store

# Default configuration (can be overridden by mounting a volume)
COPY config.yaml /etc/artifact-store/config.yaml

ENV ARTIFACT_STORE_CONFIG=/etc/artifact-store/config.yaml

ENTRYPOINT ["/artifact-store"]
CMD ["--help"]
