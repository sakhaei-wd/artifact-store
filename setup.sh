#!/usr/bin/env bash
# setup.sh — first-time setup script for artifact-store
# Run this once after cloning:  bash setup.sh
set -euo pipefail

REQUIRED_GO="1.23.7"

echo "==> Checking Go version..."
if ! command -v go &>/dev/null; then
  echo "ERROR: Go is not installed."
  echo "Install Go ${REQUIRED_GO} from https://go.dev/dl/"
  exit 1
fi

GO_VERSION=$(go version | awk '{print $3}' | sed 's/go//')
echo "    Found Go ${GO_VERSION}"

echo "==> Downloading Go module dependencies..."
go mod download
echo "    go mod download complete"

echo "==> Generating go.sum..."
go mod tidy
echo "    go.sum generated"

echo "==> Verifying module graph..."
go mod verify
echo "    Module graph OK"

echo ""
echo "==> Setup complete!"
echo ""
echo "Next steps:"
echo "  make docker-up     # Start MinIO"
echo "  make build         # Build the binary"
echo "  make test          # Run unit tests"
