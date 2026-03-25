package hotness

import (
	"testing"
	"time"
)

func TestRecordReturnsTrueOnceAtThreshold(t *testing.T) {
	tr := New(3, 10*time.Minute) // long window so no reset during test
	defer tr.Stop()

	if tr.Record("a") {
		t.Fatal("should not be hot after 1 request")
	}
	if tr.Record("a") {
		t.Fatal("should not be hot after 2 requests")
	}
	if !tr.Record("a") {
		t.Fatal("should be hot after 3 requests (threshold)")
	}
	// Fourth request: already crossed, should NOT return true again.
	if tr.Record("a") {
		t.Fatal("should not re-trigger after threshold crossed")
	}
}

func TestCounterResets(t *testing.T) {
	tr := New(100, 50*time.Millisecond) // very short window
	defer tr.Stop()

	tr.Record("b")
	tr.Record("b")
	if tr.Count("b") != 2 {
		t.Fatalf("expected 2, got %d", tr.Count("b"))
	}

	time.Sleep(100 * time.Millisecond)

	if tr.Count("b") != 0 {
		t.Fatalf("expected 0 after reset, got %d", tr.Count("b"))
	}
}

func TestHotCount(t *testing.T) {
	tr := New(2, 10*time.Minute)
	defer tr.Stop()

	tr.Record("x")
	tr.Record("x")
	tr.Record("y")
	tr.Record("y")

	if tr.HotCount() != 2 {
		t.Fatalf("expected 2 hot, got %d", tr.HotCount())
	}
}
