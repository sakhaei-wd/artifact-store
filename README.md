# artifact-store

A production-grade Linux artifact storage CLI built in Go, backed by **MinIO** S3-compatible object storage.

Designed for CI/CD pipelines that produce Linux binaries, packages, archives, and log files — and need a reliable, auditable place to store them.

---

## Table of Contents

- [Overview](#overview)
- [Architecture](#architecture)
- [Project Structure](#project-structure)
- [Prerequisites](#prerequisites)
- [Local Environment Setup](#local-environment-setup)
- [Build Instructions](#build-instructions)
- [Running the Application](#running-the-application)
- [Configuration](#configuration)
- [Testing](#testing)
- [Object Naming Strategy](#object-naming-strategy)
- [Metadata Schema](#metadata-schema)
- [Design Decisions](#design-decisions)
- [Assumptions & Limitations](#assumptions--limitations)
- [Future Improvements](#future-improvements)

---

## Overview

`artifact-store` is a CLI tool that allows CI/CD systems and developers to:

- **Store** Linux artifacts (`.deb`, `.rpm`, `.tar.gz`, `.bin`, `.AppImage`, `.iso`, `.sh`, `.log`, etc.) in MinIO with integrity verification and full auditability metadata.
- **Retrieve** stored artifacts by their object key.
- **Inspect** artifact metadata without downloading (via `HEAD`).
- **List** stored artifacts with size, timestamp, and ETag.
- **Delete** stored artifacts.
- **Batch-upload** multiple files concurrently using a configurable worker pool.
- **Generate presigned URLs** for time-limited, unauthenticated artifact downloads.
- **Verify connectivity** to the storage backend.

---

## Architecture

The project uses **hexagonal architecture** (ports and adapters), which keeps business logic independent of any specific storage implementation:

```
┌───────────────────────────────────────────────────────┐
│  Driver Adapters (CLI — Cobra commands)               │
│  internal/cli/handler/                                │
└───────────────────────┬───────────────────────────────┘
                        │ calls
┌───────────────────────▼───────────────────────────────┐
│  Application Service  (use cases)                     │
│  internal/cli/service.go                              │
└──────┬────────────────────────────────────────────────┘
       │ depends on interface (StoragePort)
┌──────▼────────────────────────────────────────────────┐
│  Domain Layer (entities, port interfaces)             │
│  internal/domain/                                     │
└──────▲────────────────────────────────────────────────┘
       │ implements
┌──────┴────────────────────────────────────────────────┐
│  Infrastructure Adapter (MinIO SDK)                   │
│  internal/minio/                                      │
└───────────────────────────────────────────────────────┘
```

**Key principle:** The application service only depends on `domain.StoragePort` (an interface). The MinIO adapter is injected at startup. This means all business logic is fully unit-testable without a running MinIO instance.

---

## Project Structure

```
artifact-store/
├── cmd/
│   └── artifact-store/
│       └── main.go               # Binary entrypoint; injects version via ldflags
├── internal/
│   ├── domain/
│   │   ├── artifact.go           # Core entities: Artifact, ArtifactMetadata, domain errors
│   │   └── ports.go              # StoragePort interface (the hexagonal "port")
│   ├── config/
│   │   ├── config.go             # YAML loader with env-variable overrides & validation
│   │   └── config_test.go
│   ├── validator/
│   │   ├── validator.go          # File validation (existence, size, extension)
│   │   └── validator_test.go
│   ├── checksum/
│   │   ├── checksum.go           # SHA-256 streaming computation
│   │   └── checksum_test.go
│   ├── metadata/
│   │   ├── metadata.go           # Host-info metadata builder + MinIO header codec
│   │   └── metadata_test.go
│   ├── storage/
│   │   ├── key.go                # Collision-resistant object key generation
│   │   ├── key_test.go
│   │   └── mock/
│   │       └── storage_mock.go   # testify/mock implementation of StoragePort
│   ├── minio/
│   │   └── client.go             # MinIO SDK adapter (implements StoragePort)
│   └── cli/
│       ├── service.go            # Application service — orchestrates use cases
│       ├── service_test.go       # Unit tests using mock storage
│       ├── integration_test.go   # Integration tests (require running MinIO)
│       └── handler/
│           ├── root.go           # Root Cobra command + DI wiring
│           └── commands.go       # All sub-command implementations
├── pkg/
│   └── logger/
│       └── logger.go             # zap logger factory
├── docs/
│   └── adr/
│       ├── ADR-001-hexagonal-architecture.md
│       └── ADR-002-object-key-naming.md
├── config.yaml                   # Example / default configuration
├── Dockerfile                    # Multi-stage build targeting scratch
├── docker-compose.yml            # MinIO + optional app container
├── Makefile                      # Developer workflow shortcuts
└── README.md
```

### Package Responsibilities

| Package | Responsibility |
|---|---|
| `domain` | Business entities and port interface. Zero external dependencies. |
| `config` | YAML loading, env overrides, defaults, validation. |
| `validator` | Pure file-system validation (size, extension, existence). Testable without storage. |
| `checksum` | SHA-256 streaming hash. Dependency-free. |
| `metadata` | Host-info collection and MinIO header codec. |
| `storage` | Object key generation strategy. |
| `storage/mock` | testify/mock adapter for unit testing. |
| `minio` | MinIO SDK adapter. Implements `StoragePort`. |
| `cli` | Application use cases (upload, download, list, delete, …). |
| `cli/handler` | Cobra command definitions and dependency-injection wiring. |
| `pkg/logger` | Structured zap logger factory. |

---

## Prerequisites

| Tool | Version | Purpose |
|---|---|---|
| Go | 1.23.7+ | Build and test |
| Docker | 24.0+ | Container builds and local MinIO |
| Docker Compose | v2.20+ | Local environment orchestration |
| Make | any | Workflow shortcuts (optional) |

---

## Local Environment Setup

### 1. Clone the repository

```bash
git clone https://github.com/sakhaei-wd/artifact-store.git
cd artifact-store
```

### 2. Start MinIO

```bash
docker compose up -d minio createbuckets
```

This starts:
- **MinIO API** at `http://localhost:9000`
- **MinIO Console** at `http://localhost:9001` (login: `minioadmin` / `minioadmin`)
- A one-shot container that creates the `artifacts` bucket automatically

Verify MinIO is healthy:

```bash
docker compose ps
# minio should show "(healthy)"
```

### 3. Install Go dependencies

```bash
# One-time setup: downloads dependencies and generates go.sum
bash setup.sh

# Or manually:
go mod download && go mod tidy
```

---

## Build Instructions

### Build locally

```bash
# Using Make
make build
# Binary: ./bin/artifact-store

# Or directly
go build -o ./bin/artifact-store ./cmd/artifact-store
```

### Build with Docker

```bash
docker build -t artifact-store:latest .
```

### Cross-compile

```bash
GOOS=linux GOARCH=arm64 go build -o ./bin/artifact-store-arm64 ./cmd/artifact-store
```

---

## Running the Application

### Local binary

```bash
# Set the config path (or rely on the default: ./config.yaml)
export ARTIFACT_STORE_CONFIG=./config.yaml

# Verify connectivity
./bin/artifact-store ping

# Create/verify the bucket
./bin/artifact-store init-bucket

# Upload a single artifact
./bin/artifact-store upload ./myapp_1.0.0_amd64.deb

# Upload multiple artifacts concurrently
./bin/artifact-store batch-upload ./dist/*.deb ./dist/*.rpm

# List all stored artifacts
./bin/artifact-store list

# List artifacts from a specific date
./bin/artifact-store list --prefix artifacts/2024/01/

# Inspect artifact metadata (no download)
./bin/artifact-store inspect artifacts/2024/01/15/<uuid>/myapp_1.0.0_amd64.deb

# Download an artifact to the current directory
./bin/artifact-store download artifacts/2024/01/15/<uuid>/myapp_1.0.0_amd64.deb

# Download to a specific directory
./bin/artifact-store download artifacts/2024/01/15/<uuid>/myapp_1.0.0_amd64.deb -d /tmp/downloads

# Generate a presigned URL (valid for 1 hour)
./bin/artifact-store presign artifacts/2024/01/15/<uuid>/myapp_1.0.0_amd64.deb --expiry 3600

# Delete an artifact
./bin/artifact-store delete artifacts/2024/01/15/<uuid>/myapp_1.0.0_amd64.deb

# Delete without confirmation prompt
./bin/artifact-store delete artifacts/2024/01/15/<uuid>/myapp_1.0.0_amd64.deb --force
```

### Using Docker Compose

```bash
# Run any command inside the app container
docker compose run --rm app ping
docker compose run --rm app list

# Upload a file from the host (mounted at /artifacts in the container)
mkdir -p artifacts
cp myapp_1.0.0_amd64.deb artifacts/
docker compose run --rm app upload /artifacts/myapp_1.0.0_amd64.deb
```

### Using Docker directly

```bash
docker run --rm \
  -e MINIO_ENDPOINT=host.docker.internal:9000 \
  -e MINIO_ACCESS_KEY=minioadmin \
  -e MINIO_SECRET_KEY=minioadmin \
  -e MINIO_BUCKET=artifacts \
  -v $(pwd)/config.yaml:/etc/artifact-store/config.yaml:ro \
  -v $(pwd)/artifacts:/artifacts:ro \
  artifact-store:latest upload /artifacts/myapp.deb
```

---

## Configuration

All configuration is in `config.yaml`. Sensitive values can be supplied via environment variables, which take precedence over the YAML file — ideal for containerised deployments.

### Environment Variable Overrides

| Variable | Config Key | Default |
|---|---|---|
| `MINIO_ENDPOINT` | `storage.endpoint` | — |
| `MINIO_ACCESS_KEY` | `storage.access_key_id` | — |
| `MINIO_SECRET_KEY` | `storage.secret_access_key` | — |
| `MINIO_BUCKET` | `storage.bucket_name` | — |
| `LOG_LEVEL` | `log.level` | `info` |
| `ARTIFACT_STORE_CONFIG` | _(config file path)_ | `config.yaml` |

### Full Configuration Reference

```yaml
app:
  name: artifact-store
  version: "1.0.0"

storage:
  endpoint: "localhost:9000"      # MinIO host:port (no scheme)
  access_key_id: "minioadmin"     # Access key
  secret_access_key: "minioadmin" # Secret key
  bucket_name: "artifacts"        # Target bucket
  region: "us-east-1"             # Region (use us-east-1 for standalone MinIO)
  use_ssl: false                  # Enable TLS

upload:
  max_file_size_bytes: 536870912  # 512 MiB
  allowed_extensions:
    - ".bin"
    - ".deb"
    - ".rpm"
    - ".tar.gz"
    - ".tar.xz"
    - ".tar.bz2"
    - ".zip"
    - ".AppImage"
    - ".log"
    - ".sh"
    - ".iso"
    - ".so"
  concurrent_workers: 4           # Goroutines for batch-upload

log:
  level: "info"       # debug | info | warn | error
  format: "console"   # console | json
```

---

## Testing

### Unit Tests (no external services required)

```bash
# Using Make
make test

# Or directly
go test -v -race ./internal/... ./pkg/...

# With coverage report
make test-coverage
# Opens coverage.html in the current directory
```

### Integration Tests (requires running MinIO)

Start MinIO first (`docker compose up -d minio createbuckets`), then:

```bash
# Using Make
make test-integration

# Or directly
go test -v -tags=integration ./...

# Against a custom MinIO instance
MINIO_ENDPOINT=remote-minio:9000 \
MINIO_ACCESS_KEY=mykey \
MINIO_SECRET_KEY=mysecret \
MINIO_BUCKET=artifacts-test \
go test -v -tags=integration ./...
```

### What is Tested

| Package | Test Type | Coverage |
|---|---|---|
| `config` | Unit | YAML loading, env overrides, defaults, validation errors |
| `validator` | Unit | Existence, size limits, extension allowlist, compound extensions, case-insensitivity |
| `checksum` | Unit | SHA-256 correctness, determinism, empty file, file vs reader consistency |
| `metadata` | Unit | Field population, MinIO header codec round-trip |
| `storage` | Unit | Key format, uniqueness, date partitioning, filename sanitisation |
| `cli` | Unit | All use cases via mock storage (upload, batch, download, list, inspect, delete, presign) |
| `cli` | Integration | Full end-to-end against real MinIO (upload, download, roundtrip, list, batch, presign, delete) |

---

## Object Naming Strategy

Keys follow a **date-partitioned, UUID-scoped** structure:

```
artifacts/{year}/{month}/{day}/{uuid}/{sanitized-filename}
```

**Example:**
```
artifacts/2024/01/15/550e8400-e29b-41d4-a716-446655440000/myapp_1.0.0_amd64.deb
```

| Segment | Purpose |
|---|---|
| `artifacts/` | Namespace prefix — separates artifacts from other object types |
| `{year}/{month}/{day}/` | Time-based partitioning for listing and lifecycle policies |
| `{uuid}/` | UUIDv4 — guarantees no collisions even for concurrent uploads of same-named files |
| `{filename}` | Human-readable; spaces replaced with `_` |

See [ADR-002](docs/adr/ADR-002-object-key-naming.md) for the full rationale.

---

## Metadata Schema

Every stored artifact carries the following S3 user-defined metadata headers:

| Header | Description | Example |
|---|---|---|
| `Upload-Timestamp` | RFC3339 UTC timestamp of upload | `2024-01-15T10:30:00Z` |
| `Os` | Uploading host OS (`runtime.GOOS`) | `linux` |
| `Architecture` | CPU architecture (`runtime.GOARCH`) | `amd64` |
| `Hostname` | Hostname of the uploading machine | `build-server-01` |
| `Username` | OS user who performed the upload | `ci-runner` |
| `Sha256` | Hex-encoded SHA-256 checksum | `e3b0c442...` |
| `Original-Name` | Original filename as supplied | `myapp_1.0.0_amd64.deb` |
| `Size-Bytes` | File size in bytes | `4194304` |
| `Artifact-Type` | Detected file extension | `.deb` |

---

## Design Decisions

### Hexagonal Architecture
Business logic in `internal/cli/service.go` depends only on `domain.StoragePort`. The MinIO adapter is injected at startup. Unit tests use `storage/mock` — no MinIO required. See [ADR-001](docs/adr/ADR-001-hexagonal-architecture.md).

### Streaming Uploads
Files are streamed to MinIO using `io.Reader` — they are never fully loaded into memory. This keeps memory usage flat regardless of artifact size.

### SHA-256 Integrity Verification
Every artifact's SHA-256 is computed before upload and stored as user metadata. Recipients can re-compute the hash after download to verify integrity.

### Concurrent Batch Upload
`batch-upload` uses a fixed goroutine pool (`concurrent_workers` in config). This bounds memory and goroutine count regardless of input size. Each worker reports success/failure independently — a failure in one file does not abort others.

### Compound Extension Support
Validators and key builders treat `.tar.gz`, `.tar.xz`, `.tar.bz2` as single extensions. A file named `release.tar.gz` correctly resolves to extension `.tar.gz`, not `.gz`.

### Structured Logging
All logs are emitted via `go.uber.org/zap`. JSON format is recommended for production log aggregation; console format is default for development.

### Environment Variable Overrides
Credentials can be supplied via environment variables (`MINIO_ACCESS_KEY`, etc.), following twelve-factor app principles. Config file values serve as defaults.

---

## Assumptions & Limitations

- **Single bucket:** All artifacts are stored in one configured bucket. Multi-tenant or multi-bucket setups are not currently supported.
- **No authentication layer:** The CLI trusts whoever has access to the config file / environment. For production, restrict access via MinIO policies or IAM.
- **No retry on transient failures:** Upload failures are reported immediately. Retry logic is listed as a future improvement.
- **No progress bar:** Large file uploads show no intermediate progress (structured log messages are emitted on completion).
- **Linux/macOS tested:** The `scratch`-based Docker image runs only on Linux. The binary can be cross-compiled for macOS/Windows but is not the primary target.
- **No object versioning:** MinIO object versioning is not enabled. Uploading two artifacts with the same name at the same time produces two distinct objects (different UUIDs), but re-uploading will create a new key rather than updating the old one.

---

## Future Improvements

| Enhancement | Notes |
|---|---|
| Retry with exponential backoff | Wrap `Upload` / `Download` with configurable retry for transient network failures |
| Progress reporting | Use a progress bar (e.g. `cheggaaa/pb`) for large file uploads |
| MinIO bucket versioning | Enable versioning for immutable artifact history |
| Object lifecycle policies | Auto-expire old artifacts via MinIO lifecycle rules |
| Prometheus metrics | Expose upload count, latency histograms, error rates |
| CI/CD pipeline | GitHub Actions workflow for lint, test, build, and Docker push |
| Multi-bucket support | Route artifacts to different buckets based on type or project |
| Webhook notifications | Emit events on upload/delete for downstream consumers |
| Web UI | Thin HTTP API + UI for non-CLI users |
| MinIO encryption | Enable server-side encryption (SSE) for sensitive artifacts |
