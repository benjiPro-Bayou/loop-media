// Package storage presigns object uploads and checks uploaded objects.
package storage

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// ErrNotFound means the object does not exist.
var ErrNotFound = errors.New("storage: object not found")

// PresignedPut is a URL the client uploads to directly.
type PresignedPut struct {
	URL             string
	RequiredHeaders map[string]string
	ExpiresAt       time.Time
}

// ObjectStore is what domain modules need from object storage.
type ObjectStore interface {
	// PresignPut signs a PUT with Content-Type and Content-Length fixed,
	// so the store rejects any other type or size.
	PresignPut(ctx context.Context, bucket, key, contentType string, size int64, ttl time.Duration) (PresignedPut, error)
	// Size returns the stored object's size, or ErrNotFound.
	Size(ctx context.Context, bucket, key string) (int64, error)
}

// MinIO implements ObjectStore with the S3 API.
type MinIO struct {
	client *minio.Client
}

// NewMinIO connects to an S3-compatible endpoint over TLS.
func NewMinIO(endpoint, accessKey, secretKey string, secure bool) (*MinIO, error) {
	c, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: secure,
	})
	if err != nil {
		return nil, err
	}
	return &MinIO{client: c}, nil
}

// PresignPut implements ObjectStore.
func (m *MinIO) PresignPut(ctx context.Context, bucket, key, contentType string, size int64, ttl time.Duration) (PresignedPut, error) {
	h := http.Header{}
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	u, err := m.client.PresignHeader(ctx, http.MethodPut, bucket, key, ttl, url.Values{}, h)
	if err != nil {
		return PresignedPut{}, err
	}
	return PresignedPut{
		URL:             u.String(),
		RequiredHeaders: map[string]string{"Content-Type": contentType, "Content-Length": strconv.FormatInt(size, 10)},
		ExpiresAt:       time.Now().Add(ttl).UTC(),
	}, nil
}

// Size implements ObjectStore.
func (m *MinIO) Size(ctx context.Context, bucket, key string) (int64, error) {
	info, err := m.client.StatObject(ctx, bucket, key, minio.StatObjectOptions{})
	if err != nil {
		if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
			return 0, ErrNotFound
		}
		return 0, err
	}
	return info.Size, nil
}
