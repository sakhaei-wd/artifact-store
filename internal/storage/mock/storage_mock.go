// Package mock provides a testify/mock implementation of domain.StoragePort
// for use in unit tests that should not depend on a real MinIO instance.
package mock

import (
	"context"
	"io"

	"github.com/sakhaei-wd/artifact-store/internal/domain"
	"github.com/stretchr/testify/mock"
)

// StoragePort is a mock implementation of domain.StoragePort.
type StoragePort struct {
	mock.Mock
}

func (m *StoragePort) Ping(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *StoragePort) BucketExists(ctx context.Context) (bool, error) {
	args := m.Called(ctx)
	return args.Bool(0), args.Error(1)
}

func (m *StoragePort) EnsureBucket(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *StoragePort) Upload(
	ctx context.Context,
	key string,
	reader io.Reader,
	size int64,
	meta domain.ArtifactMetadata,
	contentType string,
) (string, error) {
	args := m.Called(ctx, key, reader, size, meta, contentType)
	return args.String(0), args.Error(1)
}

func (m *StoragePort) Download(ctx context.Context, key string) (io.ReadCloser, *domain.ArtifactMetadata, error) {
	args := m.Called(ctx, key)
	var rc io.ReadCloser
	if args.Get(0) != nil {
		rc = args.Get(0).(io.ReadCloser)
	}
	var meta *domain.ArtifactMetadata
	if args.Get(1) != nil {
		meta = args.Get(1).(*domain.ArtifactMetadata)
	}
	return rc, meta, args.Error(2)
}

func (m *StoragePort) GetMetadata(ctx context.Context, key string) (*domain.ArtifactMetadata, int64, error) {
	args := m.Called(ctx, key)
	var meta *domain.ArtifactMetadata
	if args.Get(0) != nil {
		meta = args.Get(0).(*domain.ArtifactMetadata)
	}
	return meta, args.Get(1).(int64), args.Error(2)
}

func (m *StoragePort) List(ctx context.Context, opts domain.ListOptions) ([]domain.ArtifactSummary, error) {
	args := m.Called(ctx, opts)
	var summaries []domain.ArtifactSummary
	if args.Get(0) != nil {
		summaries = args.Get(0).([]domain.ArtifactSummary)
	}
	return summaries, args.Error(1)
}

func (m *StoragePort) Delete(ctx context.Context, key string) error {
	args := m.Called(ctx, key)
	return args.Error(0)
}

func (m *StoragePort) GeneratePresignedURL(ctx context.Context, key string, expirySeconds int) (string, error) {
	args := m.Called(ctx, key, expirySeconds)
	return args.String(0), args.Error(1)
}
