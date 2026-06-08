// Package config loads, validates, and exposes application configuration.
// All runtime settings are read from a YAML file; no values are hardcoded.
package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is the root configuration object populated from the YAML config file.
type Config struct {
	App     AppConfig     `yaml:"app"`
	Storage StorageConfig `yaml:"storage"`
	Upload  UploadConfig  `yaml:"upload"`
	Log     LogConfig     `yaml:"log"`
}

// AppConfig holds general application settings.
type AppConfig struct {
	// Name is used in log output and presigned URL user-agent strings.
	Name string `yaml:"name"`

	// Version is injected at build time via ldflags.
	Version string `yaml:"version"`
}

// StorageConfig holds all MinIO / S3 connection parameters.
type StorageConfig struct {
	// Endpoint is the host:port of the MinIO server (e.g. "localhost:9000").
	Endpoint string `yaml:"endpoint"`

	// AccessKeyID is the MinIO access key.
	AccessKeyID string `yaml:"access_key_id"`

	// SecretAccessKey is the MinIO secret key.
	SecretAccessKey string `yaml:"secret_access_key"`

	// BucketName is the name of the bucket used to store artifacts.
	BucketName string `yaml:"bucket_name"`

	// Region is the S3 region (use "us-east-1" for standalone MinIO).
	Region string `yaml:"region"`

	// UseSSL controls whether TLS is used for the MinIO connection.
	UseSSL bool `yaml:"use_ssl"`
}

// UploadConfig defines file-validation constraints applied before upload.
type UploadConfig struct {
	// MaxFileSizeBytes is the maximum allowed file size in bytes.
	MaxFileSizeBytes int64 `yaml:"max_file_size_bytes"`

	// AllowedExtensions is the list of permitted file extensions (e.g. [".deb", ".tar.gz"]).
	AllowedExtensions []string `yaml:"allowed_extensions"`

	// ConcurrentWorkers is the number of parallel upload goroutines for batch operations.
	ConcurrentWorkers int `yaml:"concurrent_workers"`
}

// LogConfig controls structured log output.
type LogConfig struct {
	// Level is the minimum log level: "debug", "info", "warn", "error".
	Level string `yaml:"level"`

	// Format selects the log format: "json" or "console".
	Format string `yaml:"format"`
}

// Load reads and parses the YAML config file at the given path.
// Environment variable overrides are applied after parsing.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file %q: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config file %q: %w", path, err)
	}

	applyEnvOverrides(&cfg)
	setDefaults(&cfg)

	if err := validate(&cfg); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return &cfg, nil
}

// applyEnvOverrides allows sensitive fields to be supplied via environment
// variables, which is the standard pattern for containerised workloads.
func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("MINIO_ENDPOINT"); v != "" {
		cfg.Storage.Endpoint = v
	}
	if v := os.Getenv("MINIO_ACCESS_KEY"); v != "" {
		cfg.Storage.AccessKeyID = v
	}
	if v := os.Getenv("MINIO_SECRET_KEY"); v != "" {
		cfg.Storage.SecretAccessKey = v
	}
	if v := os.Getenv("MINIO_BUCKET"); v != "" {
		cfg.Storage.BucketName = v
	}
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		cfg.Log.Level = v
	}
}

// setDefaults fills in sensible defaults for optional fields.
func setDefaults(cfg *Config) {
	if cfg.App.Name == "" {
		cfg.App.Name = "artifact-store"
	}
	if cfg.Storage.Region == "" {
		cfg.Storage.Region = "us-east-1"
	}
	if cfg.Upload.MaxFileSizeBytes == 0 {
		cfg.Upload.MaxFileSizeBytes = 512 * 1024 * 1024 // 512 MiB
	}
	if cfg.Upload.ConcurrentWorkers <= 0 {
		cfg.Upload.ConcurrentWorkers = 4
	}
	if cfg.Log.Level == "" {
		cfg.Log.Level = "info"
	}
	if cfg.Log.Format == "" {
		cfg.Log.Format = "console"
	}
	if len(cfg.Upload.AllowedExtensions) == 0 {
		cfg.Upload.AllowedExtensions = []string{
			".bin", ".deb", ".rpm",
			".tar.gz", ".tar.xz", ".tar.bz2",
			".zip", ".AppImage", ".log", ".sh", ".iso", ".so",
		}
	}
}

// validate checks that all mandatory fields are present and coherent.
func validate(cfg *Config) error {
	var errs []string

	if cfg.Storage.Endpoint == "" {
		errs = append(errs, "storage.endpoint is required")
	}
	if cfg.Storage.AccessKeyID == "" {
		errs = append(errs, "storage.access_key_id is required")
	}
	if cfg.Storage.SecretAccessKey == "" {
		errs = append(errs, "storage.secret_access_key is required")
	}
	if cfg.Storage.BucketName == "" {
		errs = append(errs, "storage.bucket_name is required")
	}
	if cfg.Upload.MaxFileSizeBytes <= 0 {
		errs = append(errs, "upload.max_file_size_bytes must be > 0")
	}

	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}
