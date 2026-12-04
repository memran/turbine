package cache

import (
	"sync"
	"testing"
	"time"
)

// Items without a TTL must not enter the expiry heap: a zero time sorts first
// and used to block cleanup of every later entry forever.
func TestNonExpiringItemStaysOutOfHeap(t *testing.T) {
	c := New(Config{Prefix: ""})
	c.Set("permanent", 1, 0)

	if len(c.expHeap) != 0 {
		t.Fatalf("non-expiring item was pushed into the expiry heap (len=%d)", len(c.expHeap))
	}
}

func TestExpiredItemsAreSwept(t *testing.T) {
	c := New(Config{Prefix: ""})
	c.Set("permanent", 1, 0)
	c.Set("short", 2, 5*time.Millisecond)

	time.Sleep(20 * time.Millisecond)
	// Any Set runs lazyCleanup.
	c.Set("trigger", 3, time.Hour)

	c.mu.RLock()
	_, hasShort := c.items["short"]
	_, hasPermanent := c.items["permanent"]
	c.mu.RUnlock()

	if hasShort {
		t.Fatal("expired item was not swept")
	}
	if !hasPermanent {
		t.Fatal("non-expiring item was evicted")
	}
}

func TestConcurrentGetSet(t *testing.T) {
	c := New(Config{Prefix: ""})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				c.Set("shared", n, time.Minute)
				c.Get("shared")
				c.GetOrSet("other", func() (any, error) { return n, nil }, time.Minute)
			}
		}(i)
	}
	wg.Wait()
}
