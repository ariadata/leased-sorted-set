package leasedsortedset_test

import (
	"fmt"
	"time"

	"github.com/ariadata/leased-sorted-set"
)

func ExampleSet_workerPool() {
	s := leasedsortedset.New()
	leaseTTL := 30 * time.Second

	// Producer: enqueue work ordered by score (e.g. block height).
	s.Add("eth:100", 100)
	s.Add("eth:101", 101)
	s.Add("eth:102", 102)

	// Consumer: lease lowest available task.
	key, score, ok := s.Lease(leaseTTL)
	if !ok {
		fmt.Println("no work")
		return
	}

	// Simulate failure → release for retry.
	_ = key
	_ = score
	s.Release(key)

	// Simulate success → remove from queue.
	key, _, ok = s.Lease(leaseTTL)
	if ok {
		s.Remove(key)
	}

	fmt.Println(s.Available())
	// Output: 2
}

func ExampleSet_LeaseMax() {
	s := leasedsortedset.New()
	s.Add("old", 1)
	s.Add("new", 99)

	key, _, ok := s.LeaseMax(time.Minute)
	if ok {
		fmt.Println(key)
	}
	// Output: new
}
