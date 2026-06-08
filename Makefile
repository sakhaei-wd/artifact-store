# ─── artifact-store Makefile ──────────────────────────────────────────────────
# Usage: make <target>

BINARY     := artifact-store
CMD_DIR    := ./cmd/artifact-store
VERSION    := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS    := -ldflags="-s -w -X main.version=$(VERSION)"
BUILD_DIR  := ./bin

.PHONY: all build test test-unit test-integration lint vet fmt \
        docker-build docker-up docker-down clean help

## all: Build and test
all: test build

## build: Compile the binary to ./bin/artifact-store
build:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 go build $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY) $(CMD_DIR)
	@echo "✓ Built $(BUILD_DIR)/$(BINARY) (version: $(VERSION))"

## test: Run all unit tests with race detector
test: test-unit

## test-unit: Run unit tests (no external services required)
test-unit:
	go test -v -race -count=1 ./internal/... ./pkg/...

## test-integration: Run integration tests (requires running MinIO)
## Usage: MINIO_ENDPOINT=localhost:9000 make test-integration
test-integration:
	go test -v -race -count=1 -tags=integration ./...

## test-coverage: Run tests and generate coverage report
test-coverage:
	go test -v -race -coverprofile=coverage.out -covermode=atomic ./internal/... ./pkg/...
	go tool cover -html=coverage.out -o coverage.html
	@echo "✓ Coverage report: coverage.html"

## lint: Run golangci-lint (install: https://golangci-lint.run/usage/install)
lint:
	golangci-lint run ./...

## vet: Run go vet
vet:
	go vet ./...

## fmt: Format all Go source files
fmt:
	gofmt -s -w .

## tidy: Tidy and verify Go module dependencies
tidy:
	go mod tidy
	go mod verify

## docker-build: Build the Docker image
docker-build:
	docker build --build-arg VERSION=$(VERSION) -t $(BINARY):$(VERSION) -t $(BINARY):latest .

## docker-up: Start MinIO via Docker Compose
docker-up:
	docker compose up -d minio createbuckets
	@echo "✓ MinIO started — console: http://localhost:9001 (minioadmin / minioadmin)"

## docker-down: Stop all Docker Compose services
docker-down:
	docker compose down

## docker-run: Run the app inside Docker (pass CMD="<args>")
## Example: make docker-run CMD="ping"
docker-run:
	docker compose run --rm app $(CMD)

## clean: Remove build artifacts
clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html

## help: Show this help message
help:
	@grep -E '^## ' Makefile | sed 's/## //' | column -t -s ':'
