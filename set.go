// Package leasedsortedset provides an in-memory sorted set with TTL-based leasing.
//
// Keys are ordered by score (uint64). Workers can lease the lowest- or highest-scored
// available key, process it, then remove or release it back to the queue.
package leasedsortedset

import (
	"sync"
	"time"

	"github.com/emirpasic/gods/maps/treemap"
	"github.com/emirpasic/gods/utils"
)

type item struct {
	key         string
	score       uint64
	leasedUntil time.Time
}

func (i *item) isLeased(now time.Time) bool {
	return !i.leasedUntil.IsZero() && now.Before(i.leasedUntil)
}

type compositeKey struct {
	score uint64
	key   string
}

func comparator(a, b interface{}) int {
	ak, bk := a.(compositeKey), b.(compositeKey)
	if ak.score < bk.score {
		return -1
	} else if ak.score > bk.score {
		return 1
	}
	return utils.StringComparator(ak.key, bk.key)
}

// Set is a sorted set with TTL-based leasing.
type Set struct {
	tree  *treemap.Map
	index map[string]compositeKey
	mu    sync.RWMutex
}

// New creates a new Set.
func New() *Set {
	return &Set{
		tree:  treemap.NewWith(comparator),
		index: make(map[string]compositeKey),
	}
}

// Add adds a key with the given score only if it doesn't exist (insert-ignore).
func (s *Set) Add(key string, score uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.index[key]; exists {
		return
	}

	comp := compositeKey{score: score, key: key}
	s.tree.Put(comp, &item{key: key, score: score})
	s.index[key] = comp
}

// Remove deletes a key from the set.
func (s *Set) Remove(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	comp, exists := s.index[key]
	if !exists {
		return false
	}

	s.tree.Remove(comp)
	delete(s.index, key)
	return true
}

// Lease locks the lowest-scored available key for the given duration.
// Returns the key and score, or empty string if none available.
func (s *Set) Lease(duration time.Duration) (key string, score uint64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	it := s.tree.Iterator()
	for it.Next() {
		item := it.Value().(*item)
		if !item.isLeased(now) {
			item.leasedUntil = now.Add(duration)
			return item.key, item.score, true
		}
	}
	return "", 0, false
}

// LeaseMax locks the highest-scored available key for the given duration.
// Returns the key and score, or empty string if none available.
func (s *Set) LeaseMax(duration time.Duration) (key string, score uint64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	var maxItem *item
	it := s.tree.Iterator()
	for it.End(); it.Prev(); {
		item := it.Value().(*item)
		if !item.isLeased(now) {
			maxItem = item
			break
		}
	}

	if maxItem == nil {
		return "", 0, false
	}

	maxItem.leasedUntil = now.Add(duration)
	return maxItem.key, maxItem.score, true
}

// LeaseKey locks a specific key.
// Returns false if key doesn't exist or is already leased.
func (s *Set) LeaseKey(key string, duration time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	comp, exists := s.index[key]
	if !exists {
		return false
	}

	v, _ := s.tree.Get(comp)
	item := v.(*item)
	now := time.Now()

	if item.isLeased(now) {
		return false
	}

	item.leasedUntil = now.Add(duration)
	return true
}

// Release unlocks a key.
func (s *Set) Release(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	comp, exists := s.index[key]
	if !exists {
		return false
	}

	v, _ := s.tree.Get(comp)
	v.(*item).leasedUntil = time.Time{}
	return true
}

// Renew extends a lease (only if currently leased).
func (s *Set) Renew(key string, duration time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	comp, exists := s.index[key]
	if !exists {
		return false
	}

	v, _ := s.tree.Get(comp)
	item := v.(*item)

	if !item.isLeased(time.Now()) {
		return false
	}

	item.leasedUntil = time.Now().Add(duration)
	return true
}

// IsLeased checks if a key is currently leased.
func (s *Set) IsLeased(key string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	comp, exists := s.index[key]
	if !exists {
		return false
	}

	v, _ := s.tree.Get(comp)
	return v.(*item).isLeased(time.Now())
}

// Score returns the score of a key.
func (s *Set) Score(key string) (uint64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	comp, exists := s.index[key]
	if !exists {
		return 0, false
	}
	return comp.score, true
}

// Has checks if a key exists.
func (s *Set) Has(key string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, exists := s.index[key]
	return exists
}

// UpdateScore changes a key's score (preserves lease).
func (s *Set) UpdateScore(key string, score uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	old, exists := s.index[key]
	if !exists {
		return false
	}

	v, _ := s.tree.Get(old)
	item := v.(*item)

	s.tree.Remove(old)
	item.score = score
	comp := compositeKey{score: score, key: key}
	s.tree.Put(comp, item)
	s.index[key] = comp
	return true
}

// Min returns the lowest-scored key (leased or not).
func (s *Set) Min() (key string, score uint64, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	it := s.tree.Iterator()
	if it.Next() {
		item := it.Value().(*item)
		return item.key, item.score, true
	}
	return "", 0, false
}

// MinAvailable returns the lowest-scored unleased key.
func (s *Set) MinAvailable() (key string, score uint64, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	now := time.Now()
	it := s.tree.Iterator()
	for it.Next() {
		item := it.Value().(*item)
		if !item.isLeased(now) {
			return item.key, item.score, true
		}
	}
	return "", 0, false
}

// Size returns total count.
func (s *Set) Size() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tree.Size()
}

// Available returns count of unleased keys.
func (s *Set) Available() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	now := time.Now()
	count := 0
	it := s.tree.Iterator()
	for it.Next() {
		if !it.Value().(*item).isLeased(now) {
			count++
		}
	}
	return count
}

// Keys returns all keys in sorted order.
func (s *Set) Keys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	keys := make([]string, 0, s.tree.Size())
	it := s.tree.Iterator()
	for it.Next() {
		keys = append(keys, it.Value().(*item).key)
	}
	return keys
}

// MinScore returns the lowest score in the set.
func (s *Set) MinScore() (uint64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.tree.Empty() {
		return 0, false
	}

	key, _ := s.tree.Min()
	return key.(compositeKey).score, true
}

// MaxScore returns the highest score in the set.
func (s *Set) MaxScore() (uint64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.tree.Empty() {
		return 0, false
	}

	key, _ := s.tree.Max()
	return key.(compositeKey).score, true
}

// PruneAndKeepLast keeps the last n items (highest scores) and removes older items.
// Currently-leased items are never removed, so the set may hold more than keep
// items until those leases expire and a later prune picks them up.
func (s *Set) PruneAndKeepLast(keep uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	totalSize := s.tree.Size()
	// Compare in uint64: keep may exceed MaxInt, where int(keep) would wrap negative.
	if uint64(totalSize) <= keep {
		return
	}

	itemsToRemove := totalSize - int(keep)

	now := time.Now()
	it := s.tree.Iterator()
	keysToRemove := make([]interface{}, 0, itemsToRemove)

	for scanned := 0; scanned < itemsToRemove && it.Next(); scanned++ {
		if !it.Value().(*item).isLeased(now) {
			keysToRemove = append(keysToRemove, it.Key())
		}
	}

	for _, key := range keysToRemove {
		compKey := key.(compositeKey)
		s.tree.Remove(key)
		delete(s.index, compKey.key)
	}
}

// Clear removes everything.
func (s *Set) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tree.Clear()
	s.index = make(map[string]compositeKey)
}
