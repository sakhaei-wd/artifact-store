//go:build integration
// +build integration

// Package integration_test provides integration tests that require a running MinIO instance.
// Run with: go test -v -tags=integration ./...
// Required environment variables (or defaults):
//   MINIO_ENDPOINT    (default: localhost:9000)
//   MINIO_ACCESS_KEY  (default: minioadmin)
//   MINIO_SECRET_KEY  (default: minioadmin)
//   MINIO_BUCKET      (default: artifacts-test)
package integration_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sakhaei-wd/artifact-store/internal/cli"
	"github.com/sakhaei-wd/artifact-store/internal/config"
	"github.com/sakhaei-wd/artifact-store/internal/domain"
	minioclient "github.com/sakhaei-wd/artifact-store/internal/minio"
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func integrationConfig() *config.Config {
	return &config.Config{
		App: config.AppConfig{Name: "artifact-store-integration-test"},
		Storage: config.StorageConfig{
			Endpoint:        getEnv("MINIO_ENDPOINT", "localhost:9000"),
			AccessKeyID:     getEnv("MINIO_ACCESS_KEY", "minioadmin"),
			SecretAccessKey: getEnv("MINIO_SECRET_KEY", "minioadmin"),
			BucketName:      getEnv("MINIO_BUCKET", "artifacts-test"),
			Region:          "us-east-1",
			UseSSL:          false,
		},
		Upload: config.UploadConfig{
			MaxFileSizeBytes:  10 * 1024 * 1024,
			AllowedExtensions: []string{".deb", ".tar.gz", ".bin", ".log"},
			ConcurrentWorkers: 2,
		},
		Log: config.LogConfig{Level: "debug", Format: "console"},
	}
}

func newTestService(t *testing.T) *cli.Service {
	t.Helper()
	cfg := integrationConfig()
	log, err := zap.NewDevelopment()
	require.NoError(t, err)

	store, err := minioclient.New(&cfg.Storage, log)
	require.NoError(t, err)

	svc := cli.NewService(store, cfg, log)

	// Ensure test bucket exists
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, svc.EnsureBucket(ctx))
	return svc
}

func writeTempArtifact(t *testing.T, name string, size int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	content := bytes.Repeat([]byte("artifact content "), size)
	require.NoError(t, os.WriteFile(path, content, 0600))
	return path
}

// ─── Connectivity ─────────────────────────────────────────────────────────────

func TestIntegration_Ping(t *testing.T) {
	svc := newTestService(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, svc.Ping(ctx))
}

// ─── Upload & Inspect ─────────────────────────────────────────────────────────

func TestIntegration_Upload_And_Inspect(t *testing.T) {
	svc := newTestService(t)
	path := writeTempArtifact(t, "integ_app_1.0.0_amd64.deb", 512)

	ctx := context.Background()

	result, err := svc.Upload(ctx, path)
	require.NoError(t, err)
	assert.NotEmpty(t, result.ObjectKey)
	assert.Len(t, result.SHA256, 64)
	assert.Greater(t, result.Size, int64(0))

	// Inspect via HEAD — no download
	meta, size, err := svc.Inspect(ctx, result.ObjectKey)
	require.NoError(t, err)
	assert.Equal(t, result.SHA256, meta.SHA256)
	assert.Equal(t, "integ_app_1.0.0_amd64.deb", meta.OriginalName)
	assert.Equal(t, ".deb", meta.ArtifactType)
	assert.Equal(t, "linux", meta.OS)
	assert.NotEmpty(t, meta.Hostname)
	assert.NotEmpty(t, meta.Username)
	assert.EqualValues(t, result.Size, size)

	// Cleanup
	require.NoError(t, svc.Delete(ctx, result.ObjectKey))
}

// ─── Download ─────────────────────────────────────────────────────────────────

func TestIntegration_Upload_Download_Roundtrip(t *testing.T) {
	svc := newTestService(t)
	content := bytes.Repeat([]byte("binary data for roundtrip test"), 100)
	dir := t.TempDir()
	uploadPath := filepath.Join(dir, "roundtrip.bin")
	require.NoError(t, os.WriteFile(uploadPath, content, 0600))

	ctx := context.Background()

	result, err := svc.Upload(ctx, uploadPath)
	require.NoError(t, err)
	t.Cleanup(func() { svc.Delete(context.Background(), result.ObjectKey) })

	downloadDir := t.TempDir()
	require.NoError(t, svc.Download(ctx, result.ObjectKey, downloadDir))

	downloaded, err := os.ReadFile(filepath.Join(downloadDir, "roundtrip.bin"))
	require.NoError(t, err)
	assert.Equal(t, content, downloaded, "downloaded content must match uploaded content")
}

// ─── List ─────────────────────────────────────────────────────────────────────

func TestIntegration_List(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	// Upload two artifacts
	paths := []string{
		writeTempArtifact(t, "list_test_a.deb", 64),
		writeTempArtifact(t, "list_test_b.deb", 64),
	}

	var keys []string
	for _, p := range paths {
		r, err := svc.Upload(ctx, p)
		require.NoError(t, err)
		keys = append(keys, r.ObjectKey)
	}
	t.Cleanup(func() {
		for _, k := range keys {
			svc.Delete(context.Background(), k)
		}
	})

	summaries, err := svc.List(ctx, domain.ListOptions{Recursive: true, Prefix: "artifacts/"})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(summaries), 2)
}

// ─── Batch Upload ─────────────────────────────────────────────────────────────

func TestIntegration_BatchUpload(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	files := []string{
		writeTempArtifact(t, "batch_a.deb", 32),
		writeTempArtifact(t, "batch_b.tar.gz", 32),
		writeTempArtifact(t, "batch_c.log", 32),
	}

	batch := svc.BatchUpload(ctx, files)
	assert.Equal(t, 3, batch.Successful)
	assert.Equal(t, 0, batch.Failed)

	t.Cleanup(func() {
		for _, r := range batch.Results {
			if r.Err == nil {
				svc.Delete(context.Background(), r.ObjectKey)
			}
		}
	})
}

// ─── Presigned URL ────────────────────────────────────────────────────────────

func TestIntegration_PresignedURL(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	path := writeTempArtifact(t, "presign_test.deb", 16)
	result, err := svc.Upload(ctx, path)
	require.NoError(t, err)
	t.Cleanup(func() { svc.Delete(context.Background(), result.ObjectKey) })

	url, err := svc.GeneratePresignedURL(ctx, result.ObjectKey, 300)
	require.NoError(t, err)
	assert.NotEmpty(t, url)
	assert.Contains(t, url, "X-Amz-Signature")
}

// ─── Delete ───────────────────────────────────────────────────────────────────

func TestIntegration_Delete(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	path := writeTempArtifact(t, "delete_test.deb", 16)
	result, err := svc.Upload(ctx, path)
	require.NoError(t, err)

	require.NoError(t, svc.Delete(ctx, result.ObjectKey))

	// Verify it's gone
	_, _, err = svc.Inspect(ctx, result.ObjectKey)
	require.Error(t, err, "object should not exist after deletion")
}
