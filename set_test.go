package leasedsortedset_test

import (
	"math"
	"testing"
	"time"

	"github.com/ariadata/leased-sorted-set"
)

func TestAddInsertIgnore(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("a", 1)
	s.Add("a", 99)

	score, ok := s.Score("a")
	if !ok || score != 1 {
		t.Fatalf("expected score 1, got %d ok=%v", score, ok)
	}
	if s.Size() != 1 {
		t.Fatalf("expected size 1, got %d", s.Size())
	}
}

func TestLeaseLowestFirst(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("low", 10)
	s.Add("high", 20)

	key, score, ok := s.Lease(30 * time.Second)
	if !ok || key != "low" || score != 10 {
		t.Fatalf("expected low/10, got %q/%d ok=%v", key, score, ok)
	}
	if s.Available() != 1 {
		t.Fatalf("expected 1 available, got %d", s.Available())
	}
}

func TestLeaseMaxHighestFirst(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("low", 10)
	s.Add("high", 20)

	key, score, ok := s.LeaseMax(30 * time.Second)
	if !ok || key != "high" || score != 20 {
		t.Fatalf("expected high/20, got %q/%d ok=%v", key, score, ok)
	}
}

func TestLeaseSkipsLeasedItems(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("a", 1)
	s.Add("b", 2)

	if !s.LeaseKey("a", time.Minute) {
		t.Fatal("expected lease on a")
	}

	key, _, ok := s.Lease(time.Minute)
	if !ok || key != "b" {
		t.Fatalf("expected b, got %q ok=%v", key, ok)
	}
}

func TestReleaseAndRetry(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("task", 5)

	_, _, ok := s.Lease(time.Minute)
	if !ok {
		t.Fatal("expected lease")
	}
	if s.IsLeased("task") != true {
		t.Fatal("expected leased")
	}

	s.Release("task")
	if s.IsLeased("task") {
		t.Fatal("expected released")
	}

	_, _, ok = s.Lease(time.Minute)
	if !ok {
		t.Fatal("expected re-lease after release")
	}
}

func TestRemove(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("x", 1)
	if !s.Remove("x") {
		t.Fatal("expected remove true")
	}
	if s.Has("x") {
		t.Fatal("key should be gone")
	}
}

func TestUpdateScorePreservesLease(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("k", 1)
	s.LeaseKey("k", time.Minute)

	if !s.UpdateScore("k", 99) {
		t.Fatal("expected update")
	}
	if !s.IsLeased("k") {
		t.Fatal("lease should be preserved")
	}
	score, _ := s.Score("k")
	if score != 99 {
		t.Fatalf("expected score 99, got %d", score)
	}
}

func TestKeysSortedOrder(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("c", 30)
	s.Add("a", 10)
	s.Add("b", 20)

	keys := s.Keys()
	if len(keys) != 3 || keys[0] != "a" || keys[1] != "b" || keys[2] != "c" {
		t.Fatalf("unexpected order: %v", keys)
	}
}

func TestPruneAndKeepLast(t *testing.T) {
	s := leasedsortedset.New()
	for i := uint64(1); i <= 5; i++ {
		s.Add(string(rune('a'+i-1)), i*10)
	}

	s.PruneAndKeepLast(2)

	if s.Size() != 2 {
		t.Fatalf("expected size 2, got %d", s.Size())
	}
	min, ok := s.MinScore()
	if !ok || min != 40 {
		t.Fatalf("expected min score 40, got %d", min)
	}
}

func TestPruneAndKeepLastHugeKeepIsNoop(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("a", 1)
	s.Add("b", 2)

	s.PruneAndKeepLast(math.MaxUint64)

	if s.Size() != 2 {
		t.Fatalf("expected size 2, got %d", s.Size())
	}
}

func TestPruneAndKeepLastSkipsLeased(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("low", 10)
	s.Add("high", 20)
	s.LeaseKey("low", time.Minute)

	s.PruneAndKeepLast(1)

	if !s.Has("low") {
		t.Fatal("leased item should survive pruning")
	}
	if s.Size() != 2 {
		t.Fatalf("expected size 2, got %d", s.Size())
	}

	s.Release("low")
	s.PruneAndKeepLast(1)

	if s.Has("low") || s.Size() != 1 {
		t.Fatalf("expected only high to remain, size=%d", s.Size())
	}
}

func TestRenewOnlyWhenLeased(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("k", 1)

	if s.Renew("k", time.Minute) {
		t.Fatal("renew should fail when not leased")
	}

	s.LeaseKey("k", 10*time.Millisecond)
	time.Sleep(20 * time.Millisecond)

	if s.Renew("k", time.Minute) {
		t.Fatal("renew should fail after lease expired")
	}
}

func TestClear(t *testing.T) {
	s := leasedsortedset.New()
	s.Add("a", 1)
	s.Clear()
	if s.Size() != 0 {
		t.Fatalf("expected empty set, got size %d", s.Size())
	}
}
