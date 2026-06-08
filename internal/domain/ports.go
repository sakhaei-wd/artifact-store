// Package domain defines the core business entities and port interfaces.
package domain

import (
	"context"
	"io"
)

// StoragePort defines the operations the application requires from any object storage backend.
// Implementations (adapters) live in the infrastructure layer and satisfy this interface.
// This allows business logic to be tested independently from MinIO or any other storage system.
type StoragePort interface {
	// Ping verifies connectivity to the storage backend.
	Ping(ctx context.Context) error

	// BucketExists reports whether the configured bucket exists and is accessible.
	BucketExists(ctx context.Context) (bool, error)

	// EnsureBucket creates the configured bucket if it does not already exist.
	EnsureBucket(ctx context.Context) error

	// Upload stores an artifact and its metadata. Returns the ETag on success.
	Upload(ctx context.Context, key string, reader io.Reader, size int64, meta ArtifactMetadata, contentType string) (string, error)

	// Download retrieves an artifact by its object key.
	Download(ctx context.Context, key string) (io.ReadCloser, *ArtifactMetadata, error)

	// GetMetadata retrieves only the metadata for an artifact (HEAD operation).
	GetMetadata(ctx context.Context, key string) (*ArtifactMetadata, int64, error)

	// List returns a summary of all artifacts matching the given options.
	List(ctx context.Context, opts ListOptions) ([]ArtifactSummary, error)

	// Delete removes an artifact by its object key.
	Delete(ctx context.Context, key string) error

	// GeneratePresignedURL produces a time-limited GET URL for the given key.
	GeneratePresignedURL(ctx context.Context, key string, expirySeconds int) (string, error)
}
