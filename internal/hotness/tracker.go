package hotness

import (
	"sync"
	"time"
)

// Tracker implements a fixed-window request counter for hotness detection.
// Every windowDuration, all counters reset to zero.
// An object is "hot" when its count reaches the threshold within a window.
type Tracker struct {
	threshold int
	window    time.Duration

	mu       sync.Mutex
	counts   map[string]int
	stopCh   chan struct{}
	stopped  bool
}

func New(threshold int, window time.Duration) *Tracker {
	t := &Tracker{
		threshold: threshold,
		window:    window,
		counts:    make(map[string]int),
		stopCh:    make(chan struct{}),
	}
	go t.resetLoop()
	return t
}

// Record increments the counter for key and returns true if the key
// just crossed the hot threshold (returns true exactly once per window).
func (t *Tracker) Record(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.counts[key]++
	return t.counts[key] == t.threshold
}

// Count returns the current request count for a key (for testing).
func (t *Tracker) Count(key string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.counts[key]
}

// HotCount returns the number of keys currently at or above threshold.
func (t *Tracker) HotCount() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	var n int64
	for _, c := range t.counts {
		if c >= t.threshold {
			n++
		}
	}
	return n
}

func (t *Tracker) resetLoop() {
	ticker := time.NewTicker(t.window)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			t.mu.Lock()
			t.counts = make(map[string]int)
			t.mu.Unlock()
		case <-t.stopCh:
			return
		}
	}
}

func (t *Tracker) Stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.stopped {
		t.stopped = true
		close(t.stopCh)
	}
}
