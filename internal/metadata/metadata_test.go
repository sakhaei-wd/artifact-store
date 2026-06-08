package metadata_test

import (
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/sakhaei-wd/artifact-store/internal/domain"
	"github.com/sakhaei-wd/artifact-store/internal/metadata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuild_PopulatesRequiredFields(t *testing.T) {
	before := time.Now().UTC()
	m := metadata.Build("myapp_1.0.0.deb", "abc123sha256", ".deb", 1024)
	after := time.Now().UTC()

	assert.Equal(t, "myapp_1.0.0.deb", m.OriginalName)
	assert.Equal(t, "abc123sha256", m.SHA256)
	assert.Equal(t, ".deb", m.ArtifactType)
	assert.Equal(t, "1024", m.SizeBytes)
	assert.Equal(t, runtime.GOOS, m.OS)
	assert.Equal(t, runtime.GOARCH, m.Architecture)
	assert.NotEmpty(t, m.Hostname)
	assert.NotEmpty(t, m.Username)

	// Timestamp must be within test window
	ts, err := time.Parse(time.RFC3339, m.UploadTimestamp)
	require.NoError(t, err, "UploadTimestamp must be valid RFC3339")
	assert.True(t, !ts.Before(before) && !ts.After(after),
		"UploadTimestamp %s should be between %s and %s", ts, before, after)
}

func TestBuild_DifferentArtifactTypes(t *testing.T) {
	cases := []struct {
		name         string
		originalName string
		sha256       string
		artifactType string
		size         int64
	}{
		{"deb package", "app.deb", "hash1", ".deb", 2048},
		{"rpm package", "app.rpm", "hash2", ".rpm", 4096},
		{"tar gz archive", "release.tar.gz", "hash3", ".tar.gz", 8192},
		{"binary", "app.bin", "hash4", ".bin", 512},
		{"log file", "build.log", "hash5", ".log", 256},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := metadata.Build(tc.originalName, tc.sha256, tc.artifactType, tc.size)
			assert.Equal(t, tc.originalName, m.OriginalName)
			assert.Equal(t, tc.sha256, m.SHA256)
			assert.Equal(t, tc.artifactType, m.ArtifactType)
			assert.Equal(t, strconv.FormatInt(tc.size, 10), m.SizeBytes)
		})
	}
}

func TestToMinIOHeaders_ContainsAllFields(t *testing.T) {
	m := domain.ArtifactMetadata{
		UploadTimestamp: "2024-01-15T10:30:00Z",
		OS:              "linux",
		Architecture:    "amd64",
		Hostname:        "build-server-01",
		Username:        "ci-user",
		SHA256:          "deadbeef",
		OriginalName:    "app_1.0.deb",
		SizeBytes:       "1048576",
		ArtifactType:    ".deb",
	}

	headers := metadata.ToMinIOHeaders(m)

	assert.Equal(t, "2024-01-15T10:30:00Z", headers["Upload-Timestamp"])
	assert.Equal(t, "linux", headers["Os"])
	assert.Equal(t, "amd64", headers["Architecture"])
	assert.Equal(t, "build-server-01", headers["Hostname"])
	assert.Equal(t, "ci-user", headers["Username"])
	assert.Equal(t, "deadbeef", headers["Sha256"])
	assert.Equal(t, "app_1.0.deb", headers["Original-Name"])
	assert.Equal(t, "1048576", headers["Size-Bytes"])
	assert.Equal(t, ".deb", headers["Artifact-Type"])
}

func TestFromMinIOHeaders_RoundTrip(t *testing.T) {
	original := domain.ArtifactMetadata{
		UploadTimestamp: "2024-01-15T10:30:00Z",
		OS:              "linux",
		Architecture:    "amd64",
		Hostname:        "build-server-01",
		Username:        "ci-user",
		SHA256:          "cafebabe1234",
		OriginalName:    "release.tar.gz",
		SizeBytes:       "524288",
		ArtifactType:    ".tar.gz",
	}

	headers := metadata.ToMinIOHeaders(original)
	restored := metadata.FromMinIOHeaders(headers)

	assert.Equal(t, original.UploadTimestamp, restored.UploadTimestamp)
	assert.Equal(t, original.OS, restored.OS)
	assert.Equal(t, original.Architecture, restored.Architecture)
	assert.Equal(t, original.Hostname, restored.Hostname)
	assert.Equal(t, original.Username, restored.Username)
	assert.Equal(t, original.SHA256, restored.SHA256)
	assert.Equal(t, original.OriginalName, restored.OriginalName)
	assert.Equal(t, original.SizeBytes, restored.SizeBytes)
	assert.Equal(t, original.ArtifactType, restored.ArtifactType)
}

func TestFromMinIOHeaders_EmptyHeaders(t *testing.T) {
	m := metadata.FromMinIOHeaders(map[string]string{})
	// Should not panic; all fields will be empty strings
	assert.Empty(t, m.SHA256)
	assert.Empty(t, m.OriginalName)
}
