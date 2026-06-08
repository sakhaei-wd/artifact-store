# ADR-001: Hexagonal Architecture

**Date:** 2024-01-15  
**Status:** Accepted

## Context

The service needs to be independently testable from any specific storage backend (MinIO, S3, etc.) and the business logic must not be entangled with infrastructure concerns.

## Decision

We adopt hexagonal architecture (ports and adapters):

- **Domain layer** (`internal/domain`): pure business entities and port interfaces. No imports of MinIO SDK or any infrastructure package.
- **Application layer** (`internal/cli`): use-case orchestration. Depends only on the domain interface `StoragePort`.
- **Infrastructure adapters** (`internal/minio`): concrete MinIO implementation of `StoragePort`.
- **Driver adapters** (`internal/cli/handler`): Cobra CLI commands that wire everything together.

## Consequences

✓ Business logic is fully unit-testable using the mock adapter — no real MinIO needed.  
✓ Switching from MinIO to AWS S3 or any other S3-compatible store requires only a new adapter.  
✓ Clear dependency inversion: high-level policy does not depend on low-level detail.  
✗ Slightly more boilerplate (interface + mock).
