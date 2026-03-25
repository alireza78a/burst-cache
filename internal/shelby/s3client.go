package shelby

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// S3Client talks to the Shelby S3 Gateway via path-style URLs: {endpoint}/{bucket}/{key}.
// All requests are signed with SigV4 (region "shelbyland").
// Uploads set x-amz-meta-expiration-seconds for TTL (gateway rejects uploads without it).
type S3Client struct {
	endpoint   string
	bucket     string
	region     string
	accessKey  string
	secretKey  string
	httpClient *http.Client
}

func NewS3Client(endpoint, bucket, region, accessKey, secretKey string, timeout time.Duration) *S3Client {
	if region == "" {
		region = "shelbyland"
	}
	if accessKey == "" {
		accessKey = "AKIAIOSFODNN7EXAMPLE"
	}
	if secretKey == "" {
		secretKey = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
	}
	return &S3Client{
		endpoint:  strings.TrimRight(endpoint, "/"),
		bucket:    bucket,
		region:    region,
		accessKey: accessKey,
		secretKey: secretKey,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *S3Client) objectURL(key string) string {
	key = strings.TrimLeft(key, "/")
	return fmt.Sprintf("%s/%s/%s", c.endpoint, c.bucket, key)
}

func (c *S3Client) Upload(ctx context.Context, key string, body io.Reader, size int64, ttl time.Duration) error {
	// Buffer body for SigV4 payload hash. Already buffered by the caller.
	data, err := io.ReadAll(body)
	if err != nil {
		return fmt.Errorf("shelby upload: read body: %w", err)
	}

	objURL := c.objectURL(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, objURL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("shelby upload: %w", err)
	}
	req.ContentLength = int64(len(data))
	req.Header.Set("x-amz-meta-expiration-seconds", fmt.Sprintf("%d", int(ttl.Seconds())))

	signV4(req, c.accessKey, c.secretKey, c.region, "s3", sha256Hex(data))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("shelby upload: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 300 {
		return fmt.Errorf("shelby upload: status %d for %s: %s", resp.StatusCode, objURL, string(respBody))
	}
	return nil
}

func (c *S3Client) Download(ctx context.Context, key string) (io.ReadCloser, int64, string, error) {
	objURL := c.objectURL(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, objURL, nil)
	if err != nil {
		return nil, 0, "", fmt.Errorf("shelby download: %w", err)
	}

	signV4(req, c.accessKey, c.secretKey, c.region, "s3", emptyPayloadHash)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, "", fmt.Errorf("shelby download: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, 0, "", fmt.Errorf("shelby download: status %d for %s", resp.StatusCode, objURL)
	}

	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	return resp.Body, resp.ContentLength, ct, nil
}
