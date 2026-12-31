package transitclosing

import (
	"context"

	"thundercitizen/internal/config"
	"thundercitizen/internal/spaces"
)

type Object = spaces.Object

type Store interface {
	UploadVerified(context.Context, string, string, bool) (Object, error)
	PublicURL(string) string
}

type Spaces struct {
	*spaces.Client
}

// StoreFromConfig is disabled until a bucket is configured. Credentials use
// the existing secret-file support; raw objects always retain private ACLs.
func StoreFromConfig() (Store, error) {
	bucket := config.Secret("TRANSIT_ARCHIVE_BUCKET", "")
	if bucket == "" {
		return nil, nil
	}
	endpoint := config.Secret("TRANSIT_ARCHIVE_ENDPOINT", spaces.DefaultEndpoint)
	c, err := spaces.NewFromEnv(endpoint, bucket)
	if err != nil {
		return nil, err
	}
	return &Spaces{Client: c}, nil
}
