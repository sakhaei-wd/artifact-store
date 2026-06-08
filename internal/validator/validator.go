// Package validator enforces upload constraints before any file is sent to storage.
// All validation logic is pure (no I/O dependencies) and fully unit-testable.
package validator

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sakhaei-wd/artifact-store/internal/domain"
)

// Config holds the validation thresholds loaded from application config.
type Config struct {
	MaxFileSizeBytes  int64
	AllowedExtensions []string
}

// Validator checks files against configurable upload constraints.
type Validator struct {
	cfg Config
}

// New returns a Validator configured with the given constraints.
func New(cfg Config) *Validator {
	return &Validator{cfg: cfg}
}

// Validate runs all checks against the file at the given path.
// It returns a *domain.ValidationError for the first constraint violation encountered.
func (v *Validator) Validate(path string) error {
	// 1. Existence & accessibility
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &domain.ValidationError{
				Field:   "path",
				Message: fmt.Sprintf("file does not exist: %s", path),
			}
		}
		return &domain.ValidationError{
			Field:   "path",
			Message: fmt.Sprintf("cannot access file %s: %v", path, err),
		}
	}

	// 2. Must be a regular file (not a directory or device)
	if !info.Mode().IsRegular() {
		return &domain.ValidationError{
			Field:   "path",
			Message: fmt.Sprintf("%s is not a regular file", path),
		}
	}

	// 3. File size > 0
	if info.Size() == 0 {
		return &domain.ValidationError{
			Field:   "size",
			Message: fmt.Sprintf("file %s is empty (0 bytes)", path),
		}
	}

	// 4. File size within limit
	if info.Size() > v.cfg.MaxFileSizeBytes {
		return &domain.ValidationError{
			Field: "size",
			Message: fmt.Sprintf(
				"file %s exceeds maximum allowed size: %d bytes > %d bytes",
				path, info.Size(), v.cfg.MaxFileSizeBytes,
			),
		}
	}

	// 5. Extension is allowed
	if err := v.validateExtension(path); err != nil {
		return err
	}

	return nil
}

// validateExtension checks that the file extension is in the allowed list.
// It handles compound extensions like .tar.gz, .tar.xz, .tar.bz2.
func (v *Validator) validateExtension(path string) error {
	name := filepath.Base(path)

	// Try compound extensions first (e.g. .tar.gz)
	for _, ext := range v.cfg.AllowedExtensions {
		if strings.HasSuffix(strings.ToLower(name), strings.ToLower(ext)) {
			return nil
		}
	}

	// Derive the simple extension for a clear error message
	ext := filepath.Ext(name)
	if ext == "" {
		ext = "(none)"
	}

	return &domain.ValidationError{
		Field: "extension",
		Message: fmt.Sprintf(
			"file extension %q is not allowed; allowed extensions: %s",
			ext, strings.Join(v.cfg.AllowedExtensions, ", "),
		),
	}
}

// AllowedExtensions returns a copy of the configured allowed extension list.
func (v *Validator) AllowedExtensions() []string {
	out := make([]string, len(v.cfg.AllowedExtensions))
	copy(out, v.cfg.AllowedExtensions)
	return out
}

// MaxFileSizeBytes returns the configured file size limit.
func (v *Validator) MaxFileSizeBytes() int64 {
	return v.cfg.MaxFileSizeBytes
}
