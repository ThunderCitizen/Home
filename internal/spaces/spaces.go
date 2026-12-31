// Package spaces provides shared DigitalOcean Spaces (S3-compatible) client
// construction and read-back verified uploads.
package spaces

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"thundercitizen/internal/config"
)

const DefaultEndpoint = "tor1.digitaloceanspaces.com"

// Object describes a checksum-verified uploaded object.
type Object struct {
	Key    string `json:"key"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// Client wraps a MinIO client targeting a single Spaces bucket.
type Client struct {
	client     *minio.Client
	bucket     string
	publicBase string
}

// NewFromEnv reads AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY via config.Secret
// and builds a Spaces client for endpoint and bucket. Empty endpoint defaults
// to DefaultEndpoint.
func NewFromEnv(endpoint, bucket string) (*Client, error) {
	if bucket == "" {
		return nil, fmt.Errorf("spaces: bucket is required")
	}
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	access := config.Secret("AWS_ACCESS_KEY_ID", "")
	secret := config.Secret("AWS_SECRET_ACCESS_KEY", "")
	if access == "" || secret == "" {
		return nil, fmt.Errorf("spaces: AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are required")
	}
	c, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(access, secret, ""),
		Secure: true,
	})
	if err != nil {
		return nil, err
	}
	return &Client{
		client:     c,
		bucket:     bucket,
		publicBase: "https://" + bucket + "." + endpoint,
	}, nil
}

// NewWithClient wraps an existing MinIO client (used by unit tests with custom transports).
func NewWithClient(client *minio.Client, bucket, publicBase string) *Client {
	return &Client{client: client, bucket: bucket, publicBase: publicBase}
}

// PublicURL returns the HTTPS URL for an object prefix or key in this bucket.
func (c *Client) PublicURL(prefix string) string {
	return c.publicBase + "/" + strings.Trim(prefix, "/")
}

// PutPublic uploads a local file with public-read ACL and caller-specified
// content type and Cache-Control header.
func (c *Client) PutPublic(ctx context.Context, key, file, contentType, cacheControl string) error {
	_, err := c.client.FPutObject(ctx, c.bucket, key, file, minio.PutObjectOptions{
		ContentType:  contentType,
		CacheControl: cacheControl,
		UserMetadata: map[string]string{"x-amz-acl": "public-read"},
	})
	return err
}

// UploadVerified hashes file with SHA-256, uploads it to key, and reads the
// remote object back to verify both byte length and SHA-256 match.
func (c *Client) UploadVerified(ctx context.Context, key, file string, public bool) (Object, error) {
	f, err := os.Open(file)
	if err != nil {
		return Object{}, err
	}
	defer f.Close()

	hash := sha256.New()
	size, err := io.Copy(hash, f)
	if err != nil {
		return Object{}, err
	}
	expected := hex.EncodeToString(hash.Sum(nil))

	acl, content := "private", "application/octet-stream"
	if public {
		acl = "public-read"
		content = "text/csv; charset=utf-8"
		if strings.HasSuffix(key, ".zip") {
			content = "application/zip"
		}
	}
	opts := minio.PutObjectOptions{
		ContentType:  content,
		UserMetadata: map[string]string{"x-amz-acl": acl, "sha256": expected},
	}
	if public {
		opts.ContentDisposition = "attachment; filename=" + path.Base(key)
		opts.CacheControl = "public, max-age=31536000, immutable"
	}
	if _, err = c.client.FPutObject(ctx, c.bucket, key, file, opts); err != nil {
		return Object{}, err
	}

	remote, err := c.client.GetObject(ctx, c.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return Object{}, err
	}
	defer remote.Close()

	hash.Reset()
	got, err := io.Copy(hash, remote)
	if err != nil {
		return Object{}, err
	}
	if got != size || hex.EncodeToString(hash.Sum(nil)) != expected {
		return Object{}, fmt.Errorf("uploaded object failed read-back verification: %s", key)
	}
	return Object{Key: key, SHA256: expected, Bytes: size}, nil
}
