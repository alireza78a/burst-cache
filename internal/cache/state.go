package cache

import (
	"sync"
	"time"
)

// Entry represents a live Shelby cache pointer for an object.
type Entry struct {
	ShelbyKey string
	ExpiresAt time.Time
}

// State holds in-memory cache state: which objects have live Shelby copies,
// and which are currently being uploaded.
type State struct {
	mu        sync.RWMutex
	entries   map[string]*Entry   // cache key -> Shelby entry
	uploading map[string]struct{} // cache key -> upload in progress
}

func New() *State {
	return &State{
		entries:   make(map[string]*Entry),
		uploading: make(map[string]struct{}),
	}
}

// Lookup returns the Shelby entry for a cache key, or nil if not cached or expired.
// Expired entries are cleaned up on access to prevent memory leaks.
func (s *State) Lookup(cacheKey string) *Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[cacheKey]
	if !ok {
		return nil
	}
	if time.Now().After(e.ExpiresAt) {
		delete(s.entries, cacheKey)
		return nil
	}
	return e
}

// Set stores a Shelby cache pointer.
func (s *State) Set(cacheKey string, shelbyKey string, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[cacheKey] = &Entry{
		ShelbyKey: shelbyKey,
		ExpiresAt: time.Now().Add(ttl),
	}
}

// Invalidate removes a cache entry.
func (s *State) Invalidate(cacheKey string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, cacheKey)
}

// MarkUploading attempts to mark an object as uploading.
// Returns true if successfully marked (was not already uploading).
// This prevents duplicate upload jobs.
func (s *State) MarkUploading(cacheKey string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.uploading[cacheKey]; ok {
		return false
	}
	s.uploading[cacheKey] = struct{}{}
	return true
}

// ClearUploading removes the uploading marker.
func (s *State) ClearUploading(cacheKey string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.uploading, cacheKey)
}

// IsUploading returns true if the object is currently being uploaded.
func (s *State) IsUploading(cacheKey string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.uploading[cacheKey]
	return ok
}

// LiveCount returns the number of non-expired cache entries.
func (s *State) LiveCount() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now()
	var n int64
	for _, e := range s.entries {
		if now.Before(e.ExpiresAt) {
			n++
		}
	}
	return n
}

// UploadingCount returns the number of in-progress uploads.
func (s *State) UploadingCount() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return int64(len(s.uploading))
}
