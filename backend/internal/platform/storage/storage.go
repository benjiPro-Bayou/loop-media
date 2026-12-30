// Package storage presigns object uploads and checks uploaded objects.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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
	client  *minio.Client // server-side calls
	presign *minio.Client // signs URLs for clients; may use a public host
}

// MinIOConfig says how to reach object storage.
type MinIOConfig struct {
	Endpoint  string // host:port core-api uses
	Secure    bool   // TLS to Endpoint
	AccessKey string
	SecretKey string
	// PublicEndpoint and PublicSecure, when set, are the host clients use
	// for presigned uploads (the signature covers the host). Region is
	// required with them so signing needs no network call.
	PublicEndpoint string
	PublicSecure   bool
	Region         string
}

// NewMinIO connects to an S3-compatible endpoint.
func NewMinIO(cfg MinIOConfig) (*MinIO, error) {
	creds := credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, "")
	c, err := minio.New(cfg.Endpoint, &minio.Options{Creds: creds, Secure: cfg.Secure, Region: cfg.Region})
	if err != nil {
		return nil, err
	}
	m := &MinIO{client: c, presign: c}
	if cfg.PublicEndpoint != "" {
		if m.presign, err = minio.New(cfg.PublicEndpoint, &minio.Options{Creds: creds, Secure: cfg.PublicSecure, Region: cfg.Region}); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// PresignPut implements ObjectStore.
func (m *MinIO) PresignPut(ctx context.Context, bucket, key, contentType string, size int64, ttl time.Duration) (PresignedPut, error) {
	h := http.Header{}
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	u, err := m.presign.PresignHeader(ctx, http.MethodPut, bucket, key, ttl, url.Values{}, h)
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

// FGet downloads an object to a local file.
func (m *MinIO) FGet(ctx context.Context, bucket, key, path string) error {
	err := m.client.FGetObject(ctx, bucket, key, path, minio.GetObjectOptions{})
	if err != nil && minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	return err
}

// FPut uploads a local file.
func (m *MinIO) FPut(ctx context.Context, bucket, key, path, contentType string) error {
	_, err := m.client.FPutObject(ctx, bucket, key, path, minio.PutObjectOptions{ContentType: contentType})
	return err
}

// Move copies an object to another bucket and key, then deletes the
// original. A missing source is ErrNotFound.
func (m *MinIO) Move(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) error {
	_, err := m.client.CopyObject(ctx, minio.CopyDestOptions{Bucket: dstBucket, Object: dstKey}, minio.CopySrcOptions{Bucket: srcBucket, Object: srcKey})
	if err != nil {
		if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
			return ErrNotFound
		}
		return err
	}
	return m.client.RemoveObject(ctx, srcBucket, srcKey, minio.RemoveObjectOptions{})
}

// MovePrefix moves every object under a folder of a bucket to another
// folder; both should end in /. Running it again moves what is left.
func (m *MinIO) MovePrefix(ctx context.Context, bucket, from, to string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // ends the listing when a move fails
	for o := range m.client.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: from, Recursive: true}) {
		if o.Err != nil {
			return o.Err
		}
		if err := m.Move(ctx, bucket, o.Key, bucket, to+strings.TrimPrefix(o.Key, from)); err != nil {
			return err
		}
	}
	return nil
}

// RemovePrefix deletes every object under prefix (which should end in /).
func (m *MinIO) RemovePrefix(ctx context.Context, bucket, prefix string) error {
	objs := m.client.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true})
	for e := range m.client.RemoveObjects(ctx, bucket, objs, minio.RemoveObjectsOptions{}) {
		if e.Err != nil {
			return e.Err
		}
	}
	return nil
}

// Put uploads a small object from memory.
func (m *MinIO) Put(ctx context.Context, bucket, key string, data []byte, contentType string) error {
	_, err := m.client.PutObject(ctx, bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: contentType})
	return err
}

// Remove deletes one object; a missing object is not an error.
func (m *MinIO) Remove(ctx context.Context, bucket, key string) error {
	return m.client.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{})
}

// Bucket is one bucket of a MinIO store, for modules that write small
// objects there (product photos).
type Bucket struct {
	Store *MinIO
	Name  string
}

// Put uploads a small object from memory.
func (b Bucket) Put(ctx context.Context, key string, data []byte, contentType string) error {
	return b.Store.Put(ctx, b.Name, key, data, contentType)
}

// Remove deletes one object.
func (b Bucket) Remove(ctx context.Context, key string) error {
	return b.Store.Remove(ctx, b.Name, key)
}

// Ping checks that the object store answers and bucket exists, for the
// admin health panel.
func (m *MinIO) Ping(ctx context.Context, bucket string) error {
	ok, err := m.client.BucketExists(ctx, bucket)
	if err == nil && !ok {
		err = fmt.Errorf("bucket %s missing", bucket)
	}
	return err
}
