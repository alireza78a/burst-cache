package cache

import (
	"testing"
	"time"
)

func TestLookupMiss(t *testing.T) {
	s := New()
	if s.Lookup("nope") != nil {
		t.Fatal("expected nil for missing key")
	}
}

func TestSetAndLookup(t *testing.T) {
	s := New()
	s.Set("k1", "shelby-key-1", 1*time.Hour)
	e := s.Lookup("k1")
	if e == nil {
		t.Fatal("expected entry")
	}
	if e.ShelbyKey != "shelby-key-1" {
		t.Fatalf("expected shelby-key-1, got %s", e.ShelbyKey)
	}
}

func TestLookupExpired(t *testing.T) {
	s := New()
	s.Set("k2", "shelby-key-2", 1*time.Millisecond)
	time.Sleep(5 * time.Millisecond)
	if s.Lookup("k2") != nil {
		t.Fatal("expected nil for expired entry")
	}
}

func TestInvalidate(t *testing.T) {
	s := New()
	s.Set("k3", "shelby-key-3", 1*time.Hour)
	s.Invalidate("k3")
	if s.Lookup("k3") != nil {
		t.Fatal("expected nil after invalidate")
	}
}

func TestMarkUploadingPreventsDuplicate(t *testing.T) {
	s := New()
	if !s.MarkUploading("k4") {
		t.Fatal("first mark should succeed")
	}
	if s.MarkUploading("k4") {
		t.Fatal("second mark should fail (duplicate)")
	}
	s.ClearUploading("k4")
	if !s.MarkUploading("k4") {
		t.Fatal("after clear, mark should succeed again")
	}
}

func TestLiveCount(t *testing.T) {
	s := New()
	s.Set("a", "sa", 1*time.Hour)
	s.Set("b", "sb", 1*time.Hour)
	s.Set("c", "sc", 1*time.Millisecond)
	time.Sleep(5 * time.Millisecond)

	if s.LiveCount() != 2 {
		t.Fatalf("expected 2 live, got %d", s.LiveCount())
	}
}

func TestUploadingCount(t *testing.T) {
	s := New()
	s.MarkUploading("x")
	s.MarkUploading("y")
	if s.UploadingCount() != 2 {
		t.Fatalf("expected 2, got %d", s.UploadingCount())
	}
}
