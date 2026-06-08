package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sakhaei-wd/artifact-store/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validYAML = `
app:
  name: artifact-store
  version: "1.0.0"

storage:
  endpoint: "localhost:9000"
  access_key_id: "minioadmin"
  secret_access_key: "minioadmin"
  bucket_name: "artifacts"
  region: "us-east-1"
  use_ssl: false

upload:
  max_file_size_bytes: 536870912
  allowed_extensions:
    - ".deb"
    - ".rpm"
    - ".tar.gz"
  concurrent_workers: 4

log:
  level: "info"
  format: "console"
`

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))
	return path
}

func TestLoad_ValidConfig(t *testing.T) {
	path := writeTempConfig(t, validYAML)

	cfg, err := config.Load(path)
	require.NoError(t, err)
	require.NotNil(t, cfg)

	assert.Equal(t, "artifact-store", cfg.App.Name)
	assert.Equal(t, "localhost:9000", cfg.Storage.Endpoint)
	assert.Equal(t, "minioadmin", cfg.Storage.AccessKeyID)
	assert.Equal(t, "minioadmin", cfg.Storage.SecretAccessKey)
	assert.Equal(t, "artifacts", cfg.Storage.BucketName)
	assert.Equal(t, "us-east-1", cfg.Storage.Region)
	assert.False(t, cfg.Storage.UseSSL)
	assert.EqualValues(t, 536870912, cfg.Upload.MaxFileSizeBytes)
	assert.Equal(t, []string{".deb", ".rpm", ".tar.gz"}, cfg.Upload.AllowedExtensions)
	assert.Equal(t, 4, cfg.Upload.ConcurrentWorkers)
	assert.Equal(t, "info", cfg.Log.Level)
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := config.Load("/nonexistent/path/config.yaml")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading config file")
}

func TestLoad_InvalidYAML(t *testing.T) {
	path := writeTempConfig(t, ":::invalid yaml:::")
	_, err := config.Load(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing config file")
}

func TestLoad_MissingRequiredFields(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "missing endpoint",
			yaml: `
storage:
  access_key_id: "key"
  secret_access_key: "secret"
  bucket_name: "bucket"
`,
			wantErr: "storage.endpoint is required",
		},
		{
			name: "missing access key",
			yaml: `
storage:
  endpoint: "localhost:9000"
  secret_access_key: "secret"
  bucket_name: "bucket"
`,
			wantErr: "storage.access_key_id is required",
		},
		{
			name: "missing secret key",
			yaml: `
storage:
  endpoint: "localhost:9000"
  access_key_id: "key"
  bucket_name: "bucket"
`,
			wantErr: "storage.secret_access_key is required",
		},
		{
			name: "missing bucket name",
			yaml: `
storage:
  endpoint: "localhost:9000"
  access_key_id: "key"
  secret_access_key: "secret"
`,
			wantErr: "storage.bucket_name is required",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeTempConfig(t, tc.yaml)
			_, err := config.Load(path)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestLoad_EnvOverrides(t *testing.T) {
	path := writeTempConfig(t, validYAML)

	t.Setenv("MINIO_ENDPOINT", "remote-minio:9000")
	t.Setenv("MINIO_ACCESS_KEY", "override-key")
	t.Setenv("MINIO_SECRET_KEY", "override-secret")
	t.Setenv("MINIO_BUCKET", "override-bucket")

	cfg, err := config.Load(path)
	require.NoError(t, err)

	assert.Equal(t, "remote-minio:9000", cfg.Storage.Endpoint)
	assert.Equal(t, "override-key", cfg.Storage.AccessKeyID)
	assert.Equal(t, "override-secret", cfg.Storage.SecretAccessKey)
	assert.Equal(t, "override-bucket", cfg.Storage.BucketName)
}

func TestLoad_Defaults(t *testing.T) {
	minimalYAML := `
storage:
  endpoint: "localhost:9000"
  access_key_id: "key"
  secret_access_key: "secret"
  bucket_name: "bucket"
`
	path := writeTempConfig(t, minimalYAML)
	cfg, err := config.Load(path)
	require.NoError(t, err)

	assert.Equal(t, "artifact-store", cfg.App.Name)
	assert.Equal(t, "us-east-1", cfg.Storage.Region)
	assert.EqualValues(t, 512*1024*1024, cfg.Upload.MaxFileSizeBytes)
	assert.Equal(t, 4, cfg.Upload.ConcurrentWorkers)
	assert.Equal(t, "info", cfg.Log.Level)
	assert.Equal(t, "console", cfg.Log.Format)
	assert.NotEmpty(t, cfg.Upload.AllowedExtensions)
}
