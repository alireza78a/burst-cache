package shelby

import (
	"context"
	"io"
	"time"
)

// Client abstracts Shelby object storage behind the S3 Gateway.
//
// PUT: {endpoint}/{bucket}/{key} — bucket is the Aptos address.
// GET: same path. Any non-200 is treated as a miss.
//
// Keys include a timestamp to avoid collisions (overwrite not supported).
// TTL is mandatory on upload. Range reads are not used.
type Client interface {
	// Upload stores body under key with the given TTL. size can be -1 if unknown.
	Upload(ctx context.Context, key string, body io.Reader, size int64, ttl time.Duration) error

	// Download returns the object body (caller must close), length, content type, or error.
	Download(ctx context.Context, key string) (body io.ReadCloser, contentLength int64, contentType string, err error)
}
