package proxy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/alireza/burstcache/internal/cache"
	"github.com/alireza/burstcache/internal/hotness"
	"github.com/alireza/burstcache/internal/metrics"
	"github.com/alireza/burstcache/internal/shelby"
)

type Handler struct {
	originURL     *url.URL
	originClient  *http.Client
	shelbyClient  shelby.Client
	cacheState    *cache.State
	tracker       *hotness.Tracker
	metrics       *metrics.Metrics
	shelbyTTL     time.Duration
	shelbyTimeout time.Duration
	uploadCh      chan uploadJob
}

type uploadJob struct {
	cacheKey string
	path     string
}

// CacheKey builds the cache key from the request.
// Uses origin host + URL path only. Query parameters are excluded.
func CacheKey(originHost, path string) string {
	return originHost + path
}

func New(
	originURL *url.URL,
	originClient *http.Client,
	shelbyClient shelby.Client,
	cacheState *cache.State,
	tracker *hotness.Tracker,
	m *metrics.Metrics,
	shelbyTTL time.Duration,
	shelbyTimeout time.Duration,
	uploadWorkers int,
) *Handler {
	if shelbyTimeout <= 0 {
		shelbyTimeout = 10 * time.Second
	}
	h := &Handler{
		originURL:     originURL,
		originClient:  originClient,
		shelbyClient:  shelbyClient,
		cacheState:    cacheState,
		tracker:       tracker,
		metrics:       m,
		shelbyTTL:     shelbyTTL,
		shelbyTimeout: shelbyTimeout,
		uploadCh:      make(chan uploadJob, 1000),
	}
	for i := 0; i < uploadWorkers; i++ {
		go h.uploadWorker()
	}
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.metrics.TotalRequests.Add(1)

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed. Burst Cache only proxies GET requests.", http.StatusMethodNotAllowed)
		return
	}

	// Range requests skip Shelby — partial content correctness isn't worth it yet.
	if r.Header.Get("Range") != "" {
		h.serveFromOrigin(w, r)
		return
	}

	cacheKey := CacheKey(h.originURL.Host, r.URL.Path)

	entry := h.cacheState.Lookup(cacheKey)
	if entry != nil {
		if h.serveFromShelby(w, r, cacheKey, entry) {
			return
		}
		// Shelby miss/error — fall through to origin.
	}

	justBecameHot := h.tracker.Record(cacheKey)
	if justBecameHot {
		if h.cacheState.MarkUploading(cacheKey) {
			select {
			case h.uploadCh <- uploadJob{cacheKey: cacheKey, path: r.URL.Path}:
			default:
				// Queue full — drop the upload, serve from origin.
				log.Printf("upload queue full, dropping upload for %s", cacheKey)
				h.cacheState.ClearUploading(cacheKey)
			}
		}
	}

	h.serveFromOrigin(w, r)
}

func (h *Handler) serveFromShelby(w http.ResponseWriter, r *http.Request, cacheKey string, entry *cache.Entry) bool {
	ctx, cancel := context.WithTimeout(r.Context(), h.shelbyTimeout)
	defer cancel()

	body, contentLength, contentType, err := h.shelbyClient.Download(ctx, entry.ShelbyKey)
	if err != nil {
		log.Printf("shelby read failed for %s: %v", cacheKey, err)
		h.cacheState.Invalidate(cacheKey)
		h.metrics.ShelbyFallbacks.Add(1)
		return false
	}
	defer body.Close()

	w.Header().Set("Content-Type", contentType)
	if contentLength >= 0 {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", contentLength))
	}
	w.Header().Set("X-Burst-Cache", "hit")
	w.WriteHeader(http.StatusOK)

	n, _ := io.Copy(w, body)
	h.metrics.ShelbyServed.Add(1)
	h.metrics.BytesFromShelby.Add(n)
	h.metrics.BytesOffloaded.Add(n)
	return true
}

func (h *Handler) serveFromOrigin(w http.ResponseWriter, r *http.Request) {
	originReq, err := h.buildOriginRequest(r)
	if err != nil {
		log.Printf("origin request build error: %v", err)
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
		return
	}
	resp, err := h.originClient.Do(originReq)
	if err != nil {
		log.Printf("origin error: %v", err)
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Copy response headers.
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("X-Burst-Cache", "miss")
	w.WriteHeader(resp.StatusCode)

	n, _ := io.Copy(w, resp.Body)
	h.metrics.OriginServed.Add(1)
	h.metrics.BytesFromOrigin.Add(n)
}

func (h *Handler) buildOriginRequest(r *http.Request) (*http.Request, error) {
	target := *h.originURL
	target.Path = r.URL.Path
	target.RawQuery = r.URL.RawQuery

	req, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build origin request: %w", err)
	}
	// Forward select headers.
	for _, hdr := range []string{"Accept", "Accept-Encoding", "Range", "If-None-Match", "If-Modified-Since"} {
		if v := r.Header.Get(hdr); v != "" {
			req.Header.Set(hdr, v)
		}
	}
	return req, nil
}

func (h *Handler) uploadWorker() {
	for job := range h.uploadCh {
		h.doUpload(job)
	}
}

func (h *Handler) doUpload(job uploadJob) {
	defer h.cacheState.ClearUploading(job.cacheKey)
	h.metrics.ShelbyUploadAttempts.Add(1)

	// Fetch the object from origin.
	target := *h.originURL
	target.Path = job.path

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	resp, err := h.originClient.Do(req)
	if err != nil {
		log.Printf("upload: origin fetch failed for %s: %v", job.cacheKey, err)
		h.metrics.ShelbyUploadFailures.Add(1)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("upload: origin returned %d for %s", resp.StatusCode, job.cacheKey)
		h.metrics.ShelbyUploadFailures.Add(1)
		return
	}

	// Buffer the response for upload.
	// For v0.1, we buffer because the Shelby client needs a seekable body or known size.
	// Tradeoff: this uses memory proportional to object size. Acceptable for v0.1
	// since we only upload objects that are genuinely hot (high traffic).
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("upload: read body failed for %s: %v", job.cacheKey, err)
		h.metrics.ShelbyUploadFailures.Add(1)
		return
	}

	// Validate content-length if provided.
	if resp.ContentLength >= 0 && int64(len(data)) != resp.ContentLength {
		log.Printf("upload: content-length mismatch for %s: expected %d, got %d", job.cacheKey, resp.ContentLength, len(data))
		h.metrics.ShelbyUploadFailures.Add(1)
		return
	}

	// Build a Shelby key. Include timestamp to avoid collision with expired objects
	// (since Shelby does not support overwrite).
	shelbyKey := shelbyKeyFor(job.cacheKey)

	err = h.shelbyClient.Upload(ctx, shelbyKey, bytes.NewReader(data), int64(len(data)), h.shelbyTTL)
	if err != nil {
		log.Printf("upload: shelby upload failed for %s: %v", job.cacheKey, err)
		h.metrics.ShelbyUploadFailures.Add(1)
		return
	}

	h.cacheState.Set(job.cacheKey, shelbyKey, h.shelbyTTL)
	h.metrics.ShelbyUploadSuccess.Add(1)
	log.Printf("upload: cached %s -> %s (ttl=%s)", job.cacheKey, shelbyKey, h.shelbyTTL)
}

// shelbyKeyFor generates a unique Shelby object key from the cache key.
// Includes a timestamp to avoid collisions since Shelby does not support overwrite.
func shelbyKeyFor(cacheKey string) string {
	safe := strings.ReplaceAll(cacheKey, "/", "_")
	safe = strings.ReplaceAll(safe, ":", "_")
	return fmt.Sprintf("burst/%s/%d", safe, time.Now().UnixNano())
}

// UpdateGauges updates the gauge-style metrics from current state.
// Call this periodically or before serving /metrics.
func (h *Handler) UpdateGauges() {
	h.metrics.HotObjectsCount.Store(h.tracker.HotCount())
	h.metrics.UploadingCount.Store(h.cacheState.UploadingCount())
	h.metrics.LiveCacheEntries.Store(h.cacheState.LiveCount())
}
