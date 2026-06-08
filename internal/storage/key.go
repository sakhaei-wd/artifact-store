// Package storage provides the object key generation strategy for artifact storage.
// Keys follow a hierarchical, collision-resistant naming scheme documented in the README.
package storage

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// KeyBuilder generates predictable, collision-resistant object keys for MinIO.
//
// # Naming Strategy
//
// Keys follow the pattern:
//
//	artifacts/{year}/{month}/{day}/{uuid}/{original-filename}
//
// Example:
//
//	artifacts/2024/01/15/550e8400-e29b-41d4-a716-446655440000/myapp_1.0.0_amd64.deb
//
// Rationale:
//   - Date prefix enables time-based partitioning and simplifies lifecycle policies.
//   - UUID guarantees no collisions even for concurrent uploads of identically named files.
//   - Original filename is preserved at the end for human readability and discoverability.
//   - Flat hierarchy (no nested buckets) keeps listing simple.
type KeyBuilder struct{}

// NewKeyBuilder returns a new KeyBuilder.
func NewKeyBuilder() *KeyBuilder {
	return &KeyBuilder{}
}

// Build generates a unique, time-partitioned object key for the given filename.
// It uses the provided timestamp for reproducibility in tests.
func (kb *KeyBuilder) Build(originalFilename string, t time.Time) string {
	id := uuid.New().String()
	name := filepath.Base(originalFilename)
	// Sanitize filename: replace spaces and path separators
	name = sanitizeFilename(name)

	return fmt.Sprintf(
		"artifacts/%04d/%02d/%02d/%s/%s",
		t.Year(), t.Month(), t.Day(),
		id,
		name,
	)
}

// BuildWithID generates a key with an explicit UUID — useful for testing or idempotent uploads.
func (kb *KeyBuilder) BuildWithID(originalFilename, id string, t time.Time) string {
	name := sanitizeFilename(filepath.Base(originalFilename))
	return fmt.Sprintf(
		"artifacts/%04d/%02d/%02d/%s/%s",
		t.Year(), t.Month(), t.Day(),
		id,
		name,
	)
}

// DatePrefix returns the key prefix for a given date, useful for listing by day.
func DatePrefix(t time.Time) string {
	return fmt.Sprintf("artifacts/%04d/%02d/%02d/", t.Year(), t.Month(), t.Day())
}

// sanitizeFilename replaces characters that are problematic in S3 object keys.
func sanitizeFilename(name string) string {
	// Replace spaces with underscores
	name = strings.ReplaceAll(name, " ", "_")
	// Remove any remaining path separator characters
	name = strings.ReplaceAll(name, "/", "_")
	name = strings.ReplaceAll(name, "\\", "_")
	return name
}
