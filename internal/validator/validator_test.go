package validator_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sakhaei-wd/artifact-store/internal/domain"
	"github.com/sakhaei-wd/artifact-store/internal/validator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// defaultConfig returns a validator.Config suitable for most tests.
func defaultConfig() validator.Config {
	return validator.Config{
		MaxFileSizeBytes: 10 * 1024 * 1024, // 10 MiB
		AllowedExtensions: []string{
			".bin", ".deb", ".rpm",
			".tar.gz", ".tar.xz", ".tar.bz2",
			".zip", ".AppImage", ".log", ".sh", ".iso",
		},
	}
}

// writeTempFile creates a temporary file with the given name and content.
func writeTempFile(t *testing.T, dir, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, content, 0600))
	return path
}

// ─── Existence checks ────────────────────────────────────────────────────────

func TestValidate_NonExistentFile(t *testing.T) {
	v := validator.New(defaultConfig())
	err := v.Validate("/nonexistent/path/artifact.deb")
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "path", ve.Field)
	assert.Contains(t, ve.Message, "does not exist")
}

func TestValidate_Directory(t *testing.T) {
	dir := t.TempDir()
	v := validator.New(defaultConfig())
	err := v.Validate(dir)
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "path", ve.Field)
	assert.Contains(t, ve.Message, "not a regular file")
}

// ─── Size checks ─────────────────────────────────────────────────────────────

func TestValidate_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "empty.deb", []byte{})
	v := validator.New(defaultConfig())
	err := v.Validate(path)
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "size", ve.Field)
	assert.Contains(t, ve.Message, "empty")
}

func TestValidate_FileTooLarge(t *testing.T) {
	dir := t.TempDir()
	cfg := validator.Config{
		MaxFileSizeBytes:  100,
		AllowedExtensions: []string{".bin"},
	}
	// Write 101 bytes
	path := writeTempFile(t, dir, "big.bin", make([]byte, 101))
	v := validator.New(cfg)
	err := v.Validate(path)
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "size", ve.Field)
	assert.Contains(t, ve.Message, "exceeds maximum")
}

func TestValidate_ExactSizeLimit(t *testing.T) {
	dir := t.TempDir()
	cfg := validator.Config{
		MaxFileSizeBytes:  100,
		AllowedExtensions: []string{".bin"},
	}
	// Exactly 100 bytes — should pass
	path := writeTempFile(t, dir, "exact.bin", make([]byte, 100))
	v := validator.New(cfg)
	require.NoError(t, v.Validate(path))
}

// ─── Extension checks ─────────────────────────────────────────────────────────

func TestValidate_AllowedExtensions(t *testing.T) {
	cases := []struct {
		filename string
	}{
		{"package.deb"},
		{"package.rpm"},
		{"archive.tar.gz"},
		{"archive.tar.xz"},
		{"archive.tar.bz2"},
		{"binary.bin"},
		{"archive.zip"},
		{"app.AppImage"},
		{"build.log"},
		{"install.sh"},
		{"disk.iso"},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.filename, func(t *testing.T) {
			path := writeTempFile(t, dir, tc.filename, []byte("data"))
			v := validator.New(defaultConfig())
			require.NoError(t, v.Validate(path))
		})
	}
}

func TestValidate_DisallowedExtensions(t *testing.T) {
	cases := []struct {
		filename string
	}{
		{"report.pdf"},
		{"data.csv"},
		{"script.py"},
		{"config.json"},
		{"image.png"},
		{"noextension"},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.filename, func(t *testing.T) {
			path := writeTempFile(t, dir, tc.filename, []byte("data"))
			v := validator.New(defaultConfig())
			err := v.Validate(path)
			require.Error(t, err)
			var ve *domain.ValidationError
			require.ErrorAs(t, err, &ve)
			assert.Equal(t, "extension", ve.Field)
		})
	}
}

func TestValidate_CaseInsensitiveExtension(t *testing.T) {
	dir := t.TempDir()
	cfg := validator.Config{
		MaxFileSizeBytes:  1024,
		AllowedExtensions: []string{".deb"},
	}

	cases := []string{"package.DEB", "package.Deb", "package.deb"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeTempFile(t, dir, name, []byte("data"))
			v := validator.New(cfg)
			require.NoError(t, v.Validate(path))
		})
	}
}

func TestValidate_CompoundExtension(t *testing.T) {
	dir := t.TempDir()
	cfg := validator.Config{
		MaxFileSizeBytes:  1024,
		AllowedExtensions: []string{".tar.gz", ".tar.xz"},
	}

	t.Run("tar.gz allowed", func(t *testing.T) {
		path := writeTempFile(t, dir, "release.tar.gz", []byte("data"))
		v := validator.New(cfg)
		require.NoError(t, v.Validate(path))
	})

	t.Run("tar.xz allowed", func(t *testing.T) {
		path := writeTempFile(t, dir, "release.tar.xz", []byte("data"))
		v := validator.New(cfg)
		require.NoError(t, v.Validate(path))
	})

	t.Run(".gz alone not allowed", func(t *testing.T) {
		path := writeTempFile(t, dir, "file.gz", []byte("data"))
		v := validator.New(cfg)
		err := v.Validate(path)
		require.Error(t, err)
	})
}

// ─── Happy path ───────────────────────────────────────────────────────────────

func TestValidate_ValidFile(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "myapp_1.0.0_amd64.deb", []byte("debian package data"))
	v := validator.New(defaultConfig())
	require.NoError(t, v.Validate(path))
}

// ─── Accessor tests ───────────────────────────────────────────────────────────

func TestAllowedExtensions_ReturnsCopy(t *testing.T) {
	cfg := defaultConfig()
	v := validator.New(cfg)
	exts := v.AllowedExtensions()
	assert.Equal(t, cfg.AllowedExtensions, exts)

	// Mutating the returned slice must not affect the validator
	exts[0] = ".mutated"
	assert.NotEqual(t, exts[0], v.AllowedExtensions()[0])
}

func TestMaxFileSizeBytes(t *testing.T) {
	cfg := validator.Config{
		MaxFileSizeBytes:  42,
		AllowedExtensions: []string{".bin"},
	}
	v := validator.New(cfg)
	assert.EqualValues(t, 42, v.MaxFileSizeBytes())
}

// ─── Error message quality ───────────────────────────────────────────────────

func TestValidationError_Message(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "bad.pdf", []byte("data"))
	v := validator.New(defaultConfig())
	err := v.Validate(path)
	require.Error(t, err)
	msg := err.Error()
	assert.True(t, strings.Contains(msg, "extension") || strings.Contains(msg, ".pdf"),
		"error message should reference the invalid extension")
}
