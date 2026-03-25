package shelby

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"
	"time"
)

// MockClient is a deterministic in-memory implementation of Client for testing.
type MockClient struct {
	mu      sync.Mutex
	objects map[string]*mockObject

	// Test hooks.
	UploadErr   error // if set, all uploads fail with this error
	DownloadErr error // if set, all downloads fail with this error
	UploadDelay time.Duration
}

type mockObject struct {
	data        []byte
	contentType string
	expiresAt   time.Time
}

func NewMock() *MockClient {
	return &MockClient{
		objects: make(map[string]*mockObject),
	}
}

func (m *MockClient) Upload(ctx context.Context, key string, body io.Reader, size int64, ttl time.Duration) error {
	if m.UploadDelay > 0 {
		time.Sleep(m.UploadDelay)
	}
	if m.UploadErr != nil {
		return m.UploadErr
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return fmt.Errorf("mock upload read: %w", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[key] = &mockObject{
		data:        data,
		contentType: "application/octet-stream",
		expiresAt:   time.Now().Add(ttl),
	}
	return nil
}

func (m *MockClient) Download(ctx context.Context, key string) (io.ReadCloser, int64, string, error) {
	if m.DownloadErr != nil {
		return nil, 0, "", m.DownloadErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	obj, ok := m.objects[key]
	if !ok {
		return nil, 0, "", fmt.Errorf("not found")
	}
	if time.Now().After(obj.expiresAt) {
		delete(m.objects, key)
		return nil, 0, "", fmt.Errorf("expired")
	}
	return io.NopCloser(bytes.NewReader(obj.data)), int64(len(obj.data)), obj.contentType, nil
}

// StoredKeys returns the keys currently stored (for test inspection).
func (m *MockClient) StoredKeys() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := make([]string, 0, len(m.objects))
	for k := range m.objects {
		keys = append(keys, k)
	}
	return keys
}
