// Package metadata collects host and environment information to attach to every
// uploaded artifact, enabling full auditability and traceability.
package metadata

import (
	"fmt"
	"os"
	"os/user"
	"runtime"
	"strconv"
	"time"

	"github.com/sakhaei-wd/artifact-store/internal/domain"
)

// Build constructs an ArtifactMetadata struct populated with information from
// the current host environment and the provided artifact details.
//
// The sha256 parameter must be the hex-encoded SHA-256 digest of the artifact.
// The size parameter is the file size in bytes.
// The artifactType is the file extension (e.g. ".deb").
func Build(originalName, sha256, artifactType string, size int64) domain.ArtifactMetadata {
	hostname, _ := os.Hostname()
	username := currentUsername()

	return domain.ArtifactMetadata{
		UploadTimestamp: time.Now().UTC().Format(time.RFC3339),
		OS:              runtime.GOOS,
		Architecture:    runtime.GOARCH,
		Hostname:        hostname,
		Username:        username,
		SHA256:          sha256,
		OriginalName:    originalName,
		SizeBytes:       strconv.FormatInt(size, 10),
		ArtifactType:    artifactType,
	}
}

// currentUsername returns the OS username, falling back gracefully if the
// user lookup fails (e.g. inside a minimal container).
func currentUsername() string {
	u, err := user.Current()
	if err != nil {
		// Fallback: try UID from environment
		if uid := os.Getenv("UID"); uid != "" {
			return fmt.Sprintf("uid:%s", uid)
		}
		return "unknown"
	}
	if u.Username != "" {
		return u.Username
	}
	return fmt.Sprintf("uid:%s", u.Uid)
}

// ToMinIOHeaders converts an ArtifactMetadata to a map of S3/MinIO user-defined
// metadata headers. Keys are prefixed with "X-Amz-Meta-" by the MinIO SDK.
func ToMinIOHeaders(m domain.ArtifactMetadata) map[string]string {
	return map[string]string{
		"Upload-Timestamp": m.UploadTimestamp,
		"Os":               m.OS,
		"Architecture":     m.Architecture,
		"Hostname":         m.Hostname,
		"Username":         m.Username,
		"Sha256":           m.SHA256,
		"Original-Name":    m.OriginalName,
		"Size-Bytes":       m.SizeBytes,
		"Artifact-Type":    m.ArtifactType,
	}
}

// FromMinIOHeaders reconstructs an ArtifactMetadata from the map of S3/MinIO
// user-defined metadata headers returned by a HEAD or GET request.
// The MinIO SDK strips the "X-Amz-Meta-" prefix and title-cases the keys.
func FromMinIOHeaders(headers map[string]string) domain.ArtifactMetadata {
	return domain.ArtifactMetadata{
		UploadTimestamp: headers["Upload-Timestamp"],
		OS:              headers["Os"],
		Architecture:    headers["Architecture"],
		Hostname:        headers["Hostname"],
		Username:        headers["Username"],
		SHA256:          headers["Sha256"],
		OriginalName:    headers["Original-Name"],
		SizeBytes:       headers["Size-Bytes"],
		ArtifactType:    headers["Artifact-Type"],
	}
}
