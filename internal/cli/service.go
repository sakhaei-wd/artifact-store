// Package cli provides the application use cases (service layer) that orchestrate
// domain objects, the storage port, and infrastructure helpers.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/sakhaei-wd/artifact-store/internal/checksum"
	"github.com/sakhaei-wd/artifact-store/internal/config"
	"github.com/sakhaei-wd/artifact-store/internal/domain"
	"github.com/sakhaei-wd/artifact-store/internal/metadata"
	"github.com/sakhaei-wd/artifact-store/internal/storage"
	"github.com/sakhaei-wd/artifact-store/internal/validator"
)

// Service orchestrates all artifact storage use cases.
type Service struct {
	store     domain.StoragePort
	validator *validator.Validator
	keyBuild  *storage.KeyBuilder
	log       *zap.Logger
	workers   int
}

// NewService creates a Service with all required dependencies injected.
func NewService(
	store domain.StoragePort,
	cfg *config.Config,
	log *zap.Logger,
) *Service {
	v := validator.New(validator.Config{
		MaxFileSizeBytes:  cfg.Upload.MaxFileSizeBytes,
		AllowedExtensions: cfg.Upload.AllowedExtensions,
	})
	return &Service{
		store:    store,
		validator: v,
		keyBuild: storage.NewKeyBuilder(),
		log:      log,
		workers:  cfg.Upload.ConcurrentWorkers,
	}
}

// Ping verifies connectivity to the storage backend.
func (s *Service) Ping(ctx context.Context) error {
	return s.store.Ping(ctx)
}

// EnsureBucket creates the bucket if it does not exist.
func (s *Service) EnsureBucket(ctx context.Context) error {
	return s.store.EnsureBucket(ctx)
}

// Upload validates a file and stores it in object storage.
func (s *Service) Upload(ctx context.Context, filePath string) (*domain.UploadResult, error) {
	// Validate
	if err := s.validator.Validate(filePath); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	info, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("stat file: %w", err)
	}

	// Compute checksum
	sha256sum, err := checksum.SHA256File(filePath)
	if err != nil {
		return nil, fmt.Errorf("computing checksum: %w", err)
	}

	// Build metadata
	ext := detectExtension(filePath)
	meta := metadata.Build(filepath.Base(filePath), sha256sum, ext, info.Size())

	// Generate object key
	key := s.keyBuild.Build(filePath, time.Now())

	// Open file for streaming upload
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("opening file for upload: %w", err)
	}
	defer f.Close()

	contentType := contentTypeForExtension(ext)

	s.log.Info("uploading artifact",
		zap.String("file", filePath),
		zap.String("key", key),
		zap.Int64("size", info.Size()),
		zap.String("sha256", sha256sum),
	)

	_, err = s.store.Upload(ctx, key, f, info.Size(), meta, contentType)
	if err != nil {
		return nil, fmt.Errorf("upload to storage: %w", err)
	}

	return &domain.UploadResult{
		FilePath:  filePath,
		ObjectKey: key,
		SHA256:    sha256sum,
		Size:      info.Size(),
	}, nil
}

// BatchUpload uploads multiple files concurrently using the configured worker pool.
func (s *Service) BatchUpload(ctx context.Context, filePaths []string) *domain.BatchUploadResult {
	type work struct {
		path string
	}

	jobs := make(chan work, len(filePaths))
	results := make(chan domain.UploadResult, len(filePaths))

	// Start worker goroutines
	var wg sync.WaitGroup
	for i := 0; i < s.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				res, err := s.Upload(ctx, job.path)
				if err != nil {
					results <- domain.UploadResult{FilePath: job.path, Err: err}
					continue
				}
				results <- *res
			}
		}()
	}

	// Enqueue jobs
	for _, p := range filePaths {
		jobs <- work{path: p}
	}
	close(jobs)

	// Wait then close results
	go func() {
		wg.Wait()
		close(results)
	}()

	batch := &domain.BatchUploadResult{}
	for r := range results {
		batch.Results = append(batch.Results, r)
		if r.Err != nil {
			batch.Failed++
		} else {
			batch.Successful++
		}
	}
	return batch
}

// Download retrieves an artifact to the given destination path.
func (s *Service) Download(ctx context.Context, key, destPath string) error {
	rc, meta, err := s.store.Download(ctx, key)
	if err != nil {
		return fmt.Errorf("downloading %q: %w", key, err)
	}
	defer rc.Close()

	// Use the original filename if destPath is a directory
	outPath := destPath
	if info, e := os.Stat(destPath); e == nil && info.IsDir() {
		name := meta.OriginalName
		if name == "" {
			name = filepath.Base(key)
		}
		outPath = filepath.Join(destPath, name)
	}

	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("creating destination file %q: %w", outPath, err)
	}
	defer f.Close()

	if _, err := io.Copy(f, rc); err != nil {
		return fmt.Errorf("writing to %q: %w", outPath, err)
	}

	s.log.Info("artifact downloaded",
		zap.String("key", key),
		zap.String("dest", outPath),
	)
	return nil
}

// Inspect returns the metadata for a stored artifact without downloading it.
func (s *Service) Inspect(ctx context.Context, key string) (*domain.ArtifactMetadata, int64, error) {
	return s.store.GetMetadata(ctx, key)
}

// List returns summaries of stored artifacts.
func (s *Service) List(ctx context.Context, opts domain.ListOptions) ([]domain.ArtifactSummary, error) {
	return s.store.List(ctx, opts)
}

// Delete removes an artifact from storage.
func (s *Service) Delete(ctx context.Context, key string) error {
	return s.store.Delete(ctx, key)
}

// GeneratePresignedURL returns a time-limited download URL.
func (s *Service) GeneratePresignedURL(ctx context.Context, key string, expirySeconds int) (string, error) {
	return s.store.GeneratePresignedURL(ctx, key, expirySeconds)
}

// detectExtension returns the compound extension (e.g. ".tar.gz") of a file path.
func detectExtension(path string) string {
	name := strings.ToLower(filepath.Base(path))
	compounds := []string{".tar.gz", ".tar.xz", ".tar.bz2"}
	for _, c := range compounds {
		if strings.HasSuffix(name, c) {
			return c
		}
	}
	return filepath.Ext(name)
}

// contentTypeForExtension maps common Linux artifact extensions to MIME types.
func contentTypeForExtension(ext string) string {
	switch ext {
	case ".deb":
		return "application/vnd.debian.binary-package"
	case ".rpm":
		return "application/x-rpm"
	case ".tar.gz", ".tgz":
		return "application/gzip"
	case ".tar.xz":
		return "application/x-xz"
	case ".tar.bz2":
		return "application/x-bzip2"
	case ".zip":
		return "application/zip"
	case ".AppImage":
		return "application/x-executable"
	case ".iso":
		return "application/x-iso9660-image"
	case ".sh":
		return "application/x-sh"
	case ".log":
		return "text/plain"
	default:
		return "application/octet-stream"
	}
}
