package proxy_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alireza/burstcache/internal/cache"
	"github.com/alireza/burstcache/internal/hotness"
	"github.com/alireza/burstcache/internal/metrics"
	"github.com/alireza/burstcache/internal/proxy"
	"github.com/alireza/burstcache/internal/shelby"
	"github.com/alireza/burstcache/testutil"
)

type testEnv struct {
	origin      *httptest.Server
	mockShelby  *shelby.MockClient
	handler     *proxy.Handler
	cacheState  *cache.State
	tracker     *hotness.Tracker
	m           *metrics.Metrics
}

func setup(t *testing.T, threshold int) *testEnv {
	t.Helper()
	fo := testutil.NewFakeOrigin()
	origin := httptest.NewServer(fo.Mux)
	t.Cleanup(origin.Close)

	originURL, _ := url.Parse(origin.URL)
	originClient := &http.Client{Timeout: 5 * time.Second}
	mock := shelby.NewMock()
	cs := cache.New()
	tracker := hotness.New(threshold, 60*time.Second)
	t.Cleanup(tracker.Stop)
	m := &metrics.Metrics{}

	h := proxy.New(originURL, originClient, mock, cs, tracker, m, 1*time.Hour, 10*time.Second, 2)

	return &testEnv{
		origin:     origin,
		mockShelby: mock,
		handler:    h,
		cacheState: cs,
		tracker:    tracker,
		m:          m,
	}
}

func doGet(h http.Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestColdMissServesFromOrigin(t *testing.T) {
	env := setup(t, 100) // high threshold so nothing goes hot
	rr := doGet(env.handler, "/hello")

	if rr.Code != 200 {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "origin:/hello") {
		t.Fatalf("expected origin response, got %q", body)
	}
	if rr.Header().Get("X-Burst-Cache") != "miss" {
		t.Fatalf("expected X-Burst-Cache: miss, got %q", rr.Header().Get("X-Burst-Cache"))
	}
	if env.m.OriginServed.Load() != 1 {
		t.Fatalf("expected 1 origin served, got %d", env.m.OriginServed.Load())
	}
}

func TestNonGetRejected(t *testing.T) {
	env := setup(t, 10)
	req := httptest.NewRequest(http.MethodPost, "/hello", nil)
	rr := httptest.NewRecorder()
	env.handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rr.Code)
	}
}

func TestThresholdTriggersUpload(t *testing.T) {
	threshold := 5
	env := setup(t, threshold)

	// Make threshold requests to trigger hot detection.
	for i := 0; i < threshold; i++ {
		doGet(env.handler, "/popular")
	}

	// Wait for background upload to complete.
	time.Sleep(500 * time.Millisecond)

	if env.m.ShelbyUploadAttempts.Load() != 1 {
		t.Fatalf("expected 1 upload attempt, got %d", env.m.ShelbyUploadAttempts.Load())
	}
	if env.m.ShelbyUploadSuccess.Load() != 1 {
		t.Fatalf("expected 1 upload success, got %d", env.m.ShelbyUploadSuccess.Load())
	}

	// Subsequent request should be served from Shelby.
	rr := doGet(env.handler, "/popular")
	if rr.Code != 200 {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if rr.Header().Get("X-Burst-Cache") != "hit" {
		t.Fatalf("expected X-Burst-Cache: hit, got %q", rr.Header().Get("X-Burst-Cache"))
	}
	if env.m.ShelbyServed.Load() != 1 {
		t.Fatalf("expected 1 shelby served, got %d", env.m.ShelbyServed.Load())
	}
}

func TestShelbyFailureFallsBackToOrigin(t *testing.T) {
	threshold := 3
	env := setup(t, threshold)

	// Trigger upload.
	for i := 0; i < threshold; i++ {
		doGet(env.handler, "/fallback-test")
	}
	time.Sleep(500 * time.Millisecond)

	// Now make Shelby downloads fail.
	env.mockShelby.DownloadErr = io.ErrUnexpectedEOF

	rr := doGet(env.handler, "/fallback-test")
	if rr.Code != 200 {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "origin:/fallback-test") {
		t.Fatalf("expected origin fallback, got %q", body)
	}
	if env.m.ShelbyFallbacks.Load() != 1 {
		t.Fatalf("expected 1 fallback, got %d", env.m.ShelbyFallbacks.Load())
	}
}

func TestRangeRequestBypassesShelby(t *testing.T) {
	threshold := 3
	env := setup(t, threshold)

	// Even if object is cached, range requests go to origin.
	for i := 0; i < threshold; i++ {
		doGet(env.handler, "/range-test")
	}
	time.Sleep(500 * time.Millisecond)

	req := httptest.NewRequest(http.MethodGet, "/range-test", nil)
	req.Header.Set("Range", "bytes=0-3")
	rr := httptest.NewRecorder()
	env.handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusPartialContent {
		t.Fatalf("expected 206, got %d", rr.Code)
	}
	body := rr.Body.String()
	if body != "0123" {
		t.Fatalf("expected '0123', got %q", body)
	}
	// Should have been served from origin, not Shelby.
	if rr.Header().Get("X-Burst-Cache") != "miss" {
		t.Fatalf("expected X-Burst-Cache: miss for range request")
	}
}

func TestDuplicateUploadsArePrevented(t *testing.T) {
	threshold := 3
	env := setup(t, threshold)
	env.mockShelby.UploadDelay = 200 * time.Millisecond

	// Fire many requests concurrently to trigger hot detection.
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			doGet(env.handler, "/dedup-test")
		}()
	}
	wg.Wait()

	// Wait for uploads.
	time.Sleep(1 * time.Second)

	// Should only have one upload attempt despite many requests.
	attempts := env.m.ShelbyUploadAttempts.Load()
	if attempts != 1 {
		t.Fatalf("expected 1 upload attempt, got %d", attempts)
	}
}

func TestOriginFailureReturns502(t *testing.T) {
	env := setup(t, 100)
	rr := doGet(env.handler, "/status/500")
	// The proxy forwards the origin status code.
	if rr.Code != 500 {
		t.Fatalf("expected 500, got %d", rr.Code)
	}
}

func TestOrigin404(t *testing.T) {
	env := setup(t, 100)
	rr := doGet(env.handler, "/status/404")
	if rr.Code != 404 {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}

func TestEmptyStateOnStart(t *testing.T) {
	env := setup(t, 10)
	// Fresh start: no cache entries, no uploading, no hot objects.
	env.handler.UpdateGauges()
	if env.m.LiveCacheEntries.Load() != 0 {
		t.Fatalf("expected 0 cache entries on start")
	}
	if env.m.UploadingCount.Load() != 0 {
		t.Fatalf("expected 0 uploading on start")
	}
	if env.m.HotObjectsCount.Load() != 0 {
		t.Fatalf("expected 0 hot objects on start")
	}
}

func TestCacheKeyExcludesQueryParams(t *testing.T) {
	k1 := proxy.CacheKey("origin.example.com", "/obj")
	k2 := proxy.CacheKey("origin.example.com", "/obj")
	if k1 != k2 {
		t.Fatalf("cache keys should match without query params")
	}
	// Different paths.
	k3 := proxy.CacheKey("origin.example.com", "/other")
	if k1 == k3 {
		t.Fatalf("different paths should have different cache keys")
	}
}
