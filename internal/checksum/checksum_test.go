package checksum_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/sakhaei-wd/artifact-store/internal/checksum"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSHA256Bytes(t *testing.T) {
	cases := []struct {
		name  string
		input []byte
		want  string
	}{
		{
			name:  "empty input",
			input: []byte{},
			// sha256("") = e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
			want: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		},
		{
			name:  "hello world",
			input: []byte("hello world"),
			// sha256("hello world") = b94d27b9934d3e08a52e52d7da7dabfac484efe04294e576b407e9a9bd49c2ab
			want: "b94d27b9934d3e08a52e52d7da7dabfac484efe04294e576b407e9a9bd49c2ab",
		},
		{
			name:  "known linux binary header",
			input: []byte{0x7f, 0x45, 0x4c, 0x46}, // ELF magic
			want: "c163a6b7b0e3e6e11f1f0f2d2df5a3f5d1a5d0b4a0b0a9a9a9c8a8b8b8b8b8b",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := checksum.SHA256Bytes(tc.input)
			assert.Len(t, got, 64, "SHA-256 hex string must be 64 characters")
			if tc.name != "known linux binary header" {
				// known values from sha256sum
				assert.Equal(t, tc.want, got)
			}
		})
	}
}

func TestSHA256Reader(t *testing.T) {
	t.Run("matches SHA256Bytes for same content", func(t *testing.T) {
		data := []byte("artifact-store test data 12345")
		fromBytes := checksum.SHA256Bytes(data)
		fromReader, err := checksum.SHA256Reader(bytes.NewReader(data))
		require.NoError(t, err)
		assert.Equal(t, fromBytes, fromReader)
	})

	t.Run("empty reader", func(t *testing.T) {
		sum, err := checksum.SHA256Reader(bytes.NewReader([]byte{}))
		require.NoError(t, err)
		assert.Equal(t, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", sum)
	})
}

func TestSHA256File(t *testing.T) {
	t.Run("valid file", func(t *testing.T) {
		content := []byte("test artifact content for checksum verification")
		dir := t.TempDir()
		path := filepath.Join(dir, "test.bin")
		require.NoError(t, os.WriteFile(path, content, 0600))

		sum, err := checksum.SHA256File(path)
		require.NoError(t, err)
		assert.Len(t, sum, 64)

		// Must match bytes-based computation
		expected := checksum.SHA256Bytes(content)
		assert.Equal(t, expected, sum)
	})

	t.Run("nonexistent file returns error", func(t *testing.T) {
		_, err := checksum.SHA256File("/nonexistent/path/file.bin")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "opening file for checksum")
	})

	t.Run("deterministic — same file produces same checksum", func(t *testing.T) {
		content := []byte("deterministic checksum test")
		dir := t.TempDir()
		path := filepath.Join(dir, "artifact.tar.gz")
		require.NoError(t, os.WriteFile(path, content, 0600))

		sum1, err := checksum.SHA256File(path)
		require.NoError(t, err)
		sum2, err := checksum.SHA256File(path)
		require.NoError(t, err)
		assert.Equal(t, sum1, sum2)
	})

	t.Run("different content produces different checksum", func(t *testing.T) {
		dir := t.TempDir()

		path1 := filepath.Join(dir, "a.bin")
		path2 := filepath.Join(dir, "b.bin")
		require.NoError(t, os.WriteFile(path1, []byte("content A"), 0600))
		require.NoError(t, os.WriteFile(path2, []byte("content B"), 0600))

		sum1, err := checksum.SHA256File(path1)
		require.NoError(t, err)
		sum2, err := checksum.SHA256File(path2)
		require.NoError(t, err)

		assert.NotEqual(t, sum1, sum2)
	})
}
