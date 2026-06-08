package storage_test

import (
	"strings"
	"testing"
	"time"

	"github.com/sakhaei-wd/artifact-store/internal/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var fixedTime = time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)

func TestKeyBuilder_Build_Format(t *testing.T) {
	kb := storage.NewKeyBuilder()
	key := kb.Build("myapp_1.0.0_amd64.deb", fixedTime)

	// Must start with the date-partitioned prefix
	assert.True(t, strings.HasPrefix(key, "artifacts/2024/01/15/"),
		"key should start with artifacts/2024/01/15/, got: %s", key)

	// Must end with the original filename
	assert.True(t, strings.HasSuffix(key, "/myapp_1.0.0_amd64.deb"),
		"key should end with /myapp_1.0.0_amd64.deb, got: %s", key)

	// Structure: artifacts/{year}/{month}/{day}/{uuid}/{name}
	parts := strings.Split(key, "/")
	require.Len(t, parts, 6, "key should have 6 slash-separated parts")
	assert.Equal(t, "artifacts", parts[0])
	assert.Equal(t, "2024", parts[1])
	assert.Equal(t, "01", parts[2])
	assert.Equal(t, "15", parts[3])
	// parts[4] is UUID — validate it's non-empty and looks like a UUID
	assert.Len(t, parts[4], 36, "UUID segment should be 36 chars")
	assert.Equal(t, "myapp_1.0.0_amd64.deb", parts[5])
}

func TestKeyBuilder_Build_Uniqueness(t *testing.T) {
	kb := storage.NewKeyBuilder()
	keys := make(map[string]struct{})
	for i := 0; i < 100; i++ {
		key := kb.Build("artifact.deb", fixedTime)
		assert.NotContains(t, keys, key, "duplicate key generated")
		keys[key] = struct{}{}
	}
}

func TestKeyBuilder_BuildWithID_Deterministic(t *testing.T) {
	kb := storage.NewKeyBuilder()
	id := "550e8400-e29b-41d4-a716-446655440000"

	key1 := kb.BuildWithID("release.tar.gz", id, fixedTime)
	key2 := kb.BuildWithID("release.tar.gz", id, fixedTime)

	assert.Equal(t, key1, key2, "same inputs must produce same key")
	assert.Equal(t, "artifacts/2024/01/15/550e8400-e29b-41d4-a716-446655440000/release.tar.gz", key1)
}

func TestKeyBuilder_Build_SpaceInFilename(t *testing.T) {
	kb := storage.NewKeyBuilder()
	key := kb.Build("my artifact v1.0.tar.gz", fixedTime)
	assert.NotContains(t, key, " ", "spaces must be sanitized from key")
	assert.Contains(t, key, "my_artifact_v1.0.tar.gz")
}

func TestKeyBuilder_Build_DifferentDates(t *testing.T) {
	kb := storage.NewKeyBuilder()
	t1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC)

	key1 := kb.Build("app.deb", t1)
	key2 := kb.Build("app.deb", t2)

	assert.Contains(t, key1, "artifacts/2024/01/01/")
	assert.Contains(t, key2, "artifacts/2024/12/31/")
	assert.NotEqual(t, key1, key2)
}

func TestKeyBuilder_Build_PathInFilename(t *testing.T) {
	kb := storage.NewKeyBuilder()
	// Simulate a user passing a full path rather than just a filename
	key := kb.Build("/some/local/path/to/artifact.rpm", fixedTime)
	// Should use only the base name
	assert.True(t, strings.HasSuffix(key, "/artifact.rpm"))
	assert.NotContains(t, key, "some/local/path/to")
}

func TestDatePrefix(t *testing.T) {
	cases := []struct {
		t    time.Time
		want string
	}{
		{time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC), "artifacts/2024/01/05/"},
		{time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC), "artifacts/2024/12/31/"},
		{time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), "artifacts/2025/06/01/"},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, storage.DatePrefix(tc.t))
	}
}
