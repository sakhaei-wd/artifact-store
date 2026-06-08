// Package minio provides a MinIO-backed implementation of domain.StoragePort.
// It is an infrastructure adapter in the hexagonal architecture and should never
// be imported by business-logic packages directly — only through the domain interface.
package minio

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	miniogo "github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"go.uber.org/zap"

	"github.com/sakhaei-wd/artifact-store/internal/config"
	"github.com/sakhaei-wd/artifact-store/internal/domain"
	"github.com/sakhaei-wd/artifact-store/internal/metadata"
)

// Client wraps the MinIO SDK client and implements domain.StoragePort.
type Client struct {
	client     *miniogo.Client
	bucketName string
	region     string
	log        *zap.Logger
}

// New creates and returns a connected MinIO Client using the provided configuration.
func New(cfg *config.StorageConfig, log *zap.Logger) (*Client, error) {
	mc, err := miniogo.New(cfg.Endpoint, &miniogo.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("initialising MinIO client: %w", err)
	}

	return &Client{
		client:     mc,
		bucketName: cfg.BucketName,
		region:     cfg.Region,
		log:        log,
	}, nil
}

// Ping verifies that the MinIO server is reachable by listing buckets.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.client.ListBuckets(ctx)
	if err != nil {
		return fmt.Errorf("pinging MinIO at %s: %w", c.client.EndpointURL(), err)
	}
	return nil
}

// BucketExists reports whether the configured bucket exists and is accessible.
func (c *Client) BucketExists(ctx context.Context) (bool, error) {
	exists, err := c.client.BucketExists(ctx, c.bucketName)
	if err != nil {
		return false, fmt.Errorf("checking bucket %q existence: %w", c.bucketName, err)
	}
	return exists, nil
}

// EnsureBucket creates the configured bucket if it does not already exist.
func (c *Client) EnsureBucket(ctx context.Context) error {
	exists, err := c.BucketExists(ctx)
	if err != nil {
		return err
	}
	if exists {
		c.log.Info("bucket already exists", zap.String("bucket", c.bucketName))
		return nil
	}

	if err := c.client.MakeBucket(ctx, c.bucketName, miniogo.MakeBucketOptions{
		Region: c.region,
	}); err != nil {
		return fmt.Errorf("creating bucket %q: %w", c.bucketName, err)
	}
	c.log.Info("bucket created", zap.String("bucket", c.bucketName))
	return nil
}

// Upload stores an artifact in MinIO and attaches metadata as user-defined headers.
func (c *Client) Upload(
	ctx context.Context,
	key string,
	reader io.Reader,
	size int64,
	meta domain.ArtifactMetadata,
	contentType string,
) (string, error) {
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	userMeta := metadata.ToMinIOHeaders(meta)

	info, err := c.client.PutObject(ctx, c.bucketName, key, reader, size,
		miniogo.PutObjectOptions{
			ContentType:  contentType,
			UserMetadata: userMeta,
		},
	)
	if err != nil {
		return "", fmt.Errorf("uploading object %q to bucket %q: %w", key, c.bucketName, err)
	}

	c.log.Info("artifact uploaded",
		zap.String("key", key),
		zap.Int64("size", info.Size),
		zap.String("etag", info.ETag),
	)
	return info.ETag, nil
}

// Download retrieves an artifact and its metadata from MinIO.
func (c *Client) Download(ctx context.Context, key string) (io.ReadCloser, *domain.ArtifactMetadata, error) {
	obj, err := c.client.GetObject(ctx, c.bucketName, key, miniogo.GetObjectOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("downloading object %q: %w", key, err)
	}

	stat, err := obj.Stat()
	if err != nil {
		obj.Close()
		return nil, nil, fmt.Errorf("stating downloaded object %q: %w", key, err)
	}

	meta := metadata.FromMinIOHeaders(normaliseHeaders(stat.UserMetadata))
	return obj, &meta, nil
}

// GetMetadata performs a HEAD request to retrieve only the metadata for an artifact.
func (c *Client) GetMetadata(ctx context.Context, key string) (*domain.ArtifactMetadata, int64, error) {
	stat, err := c.client.StatObject(ctx, c.bucketName, key, miniogo.StatObjectOptions{})
	if err != nil {
		return nil, 0, fmt.Errorf("stating object %q: %w", key, err)
	}

	meta := metadata.FromMinIOHeaders(normaliseHeaders(stat.UserMetadata))
	return &meta, stat.Size, nil
}

// List returns a summary of objects in the bucket matching the given options.
func (c *Client) List(ctx context.Context, opts domain.ListOptions) ([]domain.ArtifactSummary, error) {
	ch := c.client.ListObjects(ctx, c.bucketName, miniogo.ListObjectsOptions{
		Prefix:    opts.Prefix,
		Recursive: opts.Recursive,
		MaxKeys:   opts.MaxKeys,
	})

	var results []domain.ArtifactSummary
	for obj := range ch {
		if obj.Err != nil {
			return nil, fmt.Errorf("listing objects: %w", obj.Err)
		}
		results = append(results, domain.ArtifactSummary{
			Key:          obj.Key,
			Size:         obj.Size,
			LastModified: obj.LastModified,
			ETag:         strings.Trim(obj.ETag, `"`),
		})
	}
	return results, nil
}

// Delete removes an artifact from MinIO by its object key.
func (c *Client) Delete(ctx context.Context, key string) error {
	if err := c.client.RemoveObject(ctx, c.bucketName, key, miniogo.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("deleting object %q: %w", key, err)
	}
	c.log.Info("artifact deleted", zap.String("key", key))
	return nil
}

// GeneratePresignedURL produces a time-limited GET URL for the given key.
func (c *Client) GeneratePresignedURL(ctx context.Context, key string, expirySeconds int) (string, error) {
	expiry := time.Duration(expirySeconds) * time.Second
	reqParams := make(url.Values)

	presignedURL, err := c.client.PresignedGetObject(ctx, c.bucketName, key, expiry, reqParams)
	if err != nil {
		return "", fmt.Errorf("generating presigned URL for %q: %w", key, err)
	}
	return presignedURL.String(), nil
}

// normaliseHeaders converts MinIO's title-cased metadata keys to a consistent
// format compatible with metadata.FromMinIOHeaders.
// MinIO returns user metadata with the "X-Amz-Meta-" prefix stripped
// and keys in Title-Case (e.g. "Upload-Timestamp").
func normaliseHeaders(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
