// Package domain defines the core business entities and rules for the artifact storage service.
// These types are technology-agnostic and form the heart of the hexagonal architecture.
package domain

import "time"

// ArtifactType represents a supported Linux artifact type.
type ArtifactType string

const (
	ArtifactTypeBinary  ArtifactType = ".bin"
	ArtifactTypeDebPkg  ArtifactType = ".deb"
	ArtifactTypeRpmPkg  ArtifactType = ".rpm"
	ArtifactTypeTarGz   ArtifactType = ".tar.gz"
	ArtifactTypeTarXz   ArtifactType = ".tar.xz"
	ArtifactTypeTarBz2  ArtifactType = ".tar.bz2"
	ArtifactTypeZip     ArtifactType = ".zip"
	ArtifactTypeAppImage ArtifactType = ".AppImage"
	ArtifactTypeLog     ArtifactType = ".log"
	ArtifactTypeShell   ArtifactType = ".sh"
	ArtifactTypeIso     ArtifactType = ".iso"
	ArtifactTypeSO      ArtifactType = ".so"
)

// Artifact represents a Linux artifact managed by the service.
type Artifact struct {
	// ID is the unique identifier (UUID) for this artifact.
	ID string

	// Name is the original filename.
	Name string

	// OriginalPath is the local filesystem path at upload time.
	OriginalPath string

	// ObjectKey is the key used to store the artifact in S3/MinIO.
	ObjectKey string

	// Size is the file size in bytes.
	Size int64

	// ContentType is the MIME type of the artifact.
	ContentType string

	// Metadata holds all audit and traceability information.
	Metadata ArtifactMetadata

	// UploadedAt is when the artifact was stored.
	UploadedAt time.Time
}

// ArtifactMetadata holds audit and traceability data for every stored artifact.
type ArtifactMetadata struct {
	// UploadTimestamp is the RFC3339 timestamp of the upload.
	UploadTimestamp string `json:"upload_timestamp"`

	// OS is the operating system of the host that uploaded the artifact.
	OS string `json:"os"`

	// Architecture is the CPU architecture of the uploading host.
	Architecture string `json:"architecture"`

	// Hostname is the hostname of the uploading host.
	Hostname string `json:"hostname"`

	// Username is the OS user who performed the upload.
	Username string `json:"username"`

	// SHA256 is the hex-encoded SHA-256 checksum of the artifact file.
	SHA256 string `json:"sha256"`

	// OriginalName is the filename as supplied by the user.
	OriginalName string `json:"original_name"`

	// SizeBytes is the file size in bytes, stored as a string for S3 header compatibility.
	SizeBytes string `json:"size_bytes"`

	// ArtifactType is the detected file extension / type.
	ArtifactType string `json:"artifact_type"`
}

// ListOptions defines filtering and pagination parameters for listing artifacts.
type ListOptions struct {
	// Prefix filters results to objects whose key starts with this prefix.
	Prefix string

	// MaxKeys limits the number of results returned. 0 means use server default.
	MaxKeys int

	// Recursive, when true, lists objects in all virtual subdirectories.
	Recursive bool
}

// ArtifactSummary is a lightweight view used when listing stored artifacts.
type ArtifactSummary struct {
	Key          string
	Size         int64
	LastModified time.Time
	ETag         string
}

// ValidationError is returned when a file fails pre-upload validation.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

// UploadResult contains the result of a single artifact upload operation.
type UploadResult struct {
	// FilePath is the source file that was processed.
	FilePath string

	// ObjectKey is the MinIO object key where the artifact was stored.
	ObjectKey string

	// SHA256 is the checksum of the uploaded file.
	SHA256 string

	// Size is the number of bytes uploaded.
	Size int64

	// Err is non-nil if the upload failed.
	Err error
}

// BatchUploadResult holds results for a multi-file upload operation.
type BatchUploadResult struct {
	Results    []UploadResult
	Successful int
	Failed     int
}
