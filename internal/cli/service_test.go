package cli_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/zap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/sakhaei-wd/artifact-store/internal/cli"
	"github.com/sakhaei-wd/artifact-store/internal/config"
	"github.com/sakhaei-wd/artifact-store/internal/domain"
	storagemock "github.com/sakhaei-wd/artifact-store/internal/storage/mock"
)

// testConfig returns a minimal config suitable for service unit tests.
func testConfig() *config.Config {
	return &config.Config{
		Upload: config.UploadConfig{
			MaxFileSizeBytes:  10 * 1024 * 1024,
			AllowedExtensions: []string{".deb", ".rpm", ".tar.gz", ".bin", ".log", ".sh"},
			ConcurrentWorkers: 2,
		},
	}
}

func writeTestFile(t *testing.T, dir, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, content, 0600))
	return path
}

// ─── Upload ───────────────────────────────────────────────────────────────────

func TestService_Upload_Success(t *testing.T) {
	store := new(storagemock.StoragePort)
	store.On("Upload",
		mock.Anything,     // ctx
		mock.AnythingOfType("string"), // key
		mock.Anything,     // reader
		mock.AnythingOfType("int64"),  // size
		mock.AnythingOfType("domain.ArtifactMetadata"),
		mock.AnythingOfType("string"), // content type
	).Return("etag123", nil)

	dir := t.TempDir()
	path := writeTestFile(t, dir, "myapp_1.0.deb", []byte("fake deb content"))

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	result, err := svc.Upload(context.Background(), path)

	require.NoError(t, err)
	assert.Equal(t, path, result.FilePath)
	assert.NotEmpty(t, result.ObjectKey)
	assert.Len(t, result.SHA256, 64)
	assert.Greater(t, result.Size, int64(0))
	store.AssertExpectations(t)
}

func TestService_Upload_ValidationFailure_BadExtension(t *testing.T) {
	store := new(storagemock.StoragePort)

	dir := t.TempDir()
	path := writeTestFile(t, dir, "report.pdf", []byte("content"))

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	_, err := svc.Upload(context.Background(), path)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "validation failed")
	// Storage must NOT be called for invalid files
	store.AssertNotCalled(t, "Upload")
}

func TestService_Upload_ValidationFailure_NonExistent(t *testing.T) {
	store := new(storagemock.StoragePort)
	svc := cli.NewService(store, testConfig(), zap.NewNop())
	_, err := svc.Upload(context.Background(), "/no/such/file.deb")
	require.Error(t, err)
	store.AssertNotCalled(t, "Upload")
}

func TestService_Upload_StorageError(t *testing.T) {
	store := new(storagemock.StoragePort)
	store.On("Upload",
		mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything,
	).Return("", assert.AnError)

	dir := t.TempDir()
	path := writeTestFile(t, dir, "pkg.deb", []byte("content"))

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	_, err := svc.Upload(context.Background(), path)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "upload to storage")
}

// ─── Batch Upload ─────────────────────────────────────────────────────────────

func TestService_BatchUpload_AllSuccess(t *testing.T) {
	store := new(storagemock.StoragePort)
	store.On("Upload",
		mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything,
	).Return("etag", nil)

	dir := t.TempDir()
	files := []string{
		writeTestFile(t, dir, "a.deb", []byte("content a")),
		writeTestFile(t, dir, "b.deb", []byte("content b")),
		writeTestFile(t, dir, "c.deb", []byte("content c")),
	}

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	batch := svc.BatchUpload(context.Background(), files)

	assert.Equal(t, 3, batch.Successful)
	assert.Equal(t, 0, batch.Failed)
	assert.Len(t, batch.Results, 3)
}

func TestService_BatchUpload_PartialFailure(t *testing.T) {
	store := new(storagemock.StoragePort)
	store.On("Upload",
		mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything,
	).Return("etag", nil)

	dir := t.TempDir()
	files := []string{
		writeTestFile(t, dir, "good.deb", []byte("content")),
		filepath.Join(dir, "nonexistent.deb"), // does not exist
	}

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	batch := svc.BatchUpload(context.Background(), files)

	assert.Equal(t, 1, batch.Successful)
	assert.Equal(t, 1, batch.Failed)
}

// ─── Ping ─────────────────────────────────────────────────────────────────────

func TestService_Ping_Success(t *testing.T) {
	store := new(storagemock.StoragePort)
	store.On("Ping", mock.Anything).Return(nil)

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	require.NoError(t, svc.Ping(context.Background()))
	store.AssertExpectations(t)
}

func TestService_Ping_Failure(t *testing.T) {
	store := new(storagemock.StoragePort)
	store.On("Ping", mock.Anything).Return(assert.AnError)

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	require.Error(t, svc.Ping(context.Background()))
}

// ─── List ─────────────────────────────────────────────────────────────────────

func TestService_List(t *testing.T) {
	store := new(storagemock.StoragePort)
	want := []domain.ArtifactSummary{
		{Key: "artifacts/2024/01/15/uuid1/a.deb", Size: 1024},
		{Key: "artifacts/2024/01/15/uuid2/b.rpm", Size: 2048},
	}
	store.On("List", mock.Anything, mock.AnythingOfType("domain.ListOptions")).Return(want, nil)

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	results, err := svc.List(context.Background(), domain.ListOptions{Recursive: true})
	require.NoError(t, err)
	assert.Equal(t, want, results)
	store.AssertExpectations(t)
}

// ─── Delete ───────────────────────────────────────────────────────────────────

func TestService_Delete_Success(t *testing.T) {
	store := new(storagemock.StoragePort)
	store.On("Delete", mock.Anything, "artifacts/2024/01/15/uuid/app.deb").Return(nil)

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	require.NoError(t, svc.Delete(context.Background(), "artifacts/2024/01/15/uuid/app.deb"))
	store.AssertExpectations(t)
}

// ─── Inspect ──────────────────────────────────────────────────────────────────

func TestService_Inspect(t *testing.T) {
	store := new(storagemock.StoragePort)
	meta := &domain.ArtifactMetadata{
		SHA256:       "abc123",
		OriginalName: "app.deb",
		OS:           "linux",
	}
	store.On("GetMetadata", mock.Anything, "some/key").Return(meta, int64(4096), nil)

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	got, size, err := svc.Inspect(context.Background(), "some/key")
	require.NoError(t, err)
	assert.Equal(t, meta, got)
	assert.EqualValues(t, 4096, size)
}

// ─── Download ─────────────────────────────────────────────────────────────────

func TestService_Download_ToDirectory(t *testing.T) {
	store := new(storagemock.StoragePort)
	meta := &domain.ArtifactMetadata{OriginalName: "app.deb"}
	content := []byte("binary content")
	store.On("Download", mock.Anything, "key/app.deb").
		Return(io.NopCloser(newBytesReader(content)), meta, nil)

	dir := t.TempDir()
	svc := cli.NewService(store, testConfig(), zap.NewNop())
	err := svc.Download(context.Background(), "key/app.deb", dir)
	require.NoError(t, err)

	out, err := os.ReadFile(filepath.Join(dir, "app.deb"))
	require.NoError(t, err)
	assert.Equal(t, content, out)
}

// ─── Presigned URL ────────────────────────────────────────────────────────────

func TestService_GeneratePresignedURL(t *testing.T) {
	store := new(storagemock.StoragePort)
	store.On("GeneratePresignedURL", mock.Anything, "some/key", 3600).
		Return("https://minio.example.com/presigned-url", nil)

	svc := cli.NewService(store, testConfig(), zap.NewNop())
	u, err := svc.GeneratePresignedURL(context.Background(), "some/key", 3600)
	require.NoError(t, err)
	assert.Equal(t, "https://minio.example.com/presigned-url", u)
}

// helper: bytes reader wrapper
type bytesReader struct{ r io.Reader }
func (br *bytesReader) Read(p []byte) (int, error) { return br.r.Read(p) }
func newBytesReader(b []byte) io.Reader {
	return &bytesReader{r: mustNewReader(b)}
}
func mustNewReader(b []byte) io.Reader {
	pr, pw := io.Pipe()
	go func() { pw.Write(b); pw.Close() }()
	return pr
}
