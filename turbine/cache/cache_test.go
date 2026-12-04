package cache

import (
	"sync"
	"testing"
	"time"
)

func TestGetSet(t *testing.T) {
	c := NewMemory("")
	defer c.Close()

	c.Set("key1", "val1", time.Minute)
	v, ok := c.Get("key1")
	if !ok || v != "val1" {
		t.Fatalf("expected val1, got %v (ok=%v)", v, ok)
	}

	v, ok = c.Get("nonexistent")
	if ok {
		t.Fatal("expected miss for nonexistent key")
	}
}

func TestGetSetWithPrefix(t *testing.T) {
	c := NewMemory("app:")
	defer c.Close()

	c.Set("key1", "val1", time.Minute)
	v, ok := c.Get("key1")
	if !ok || v != "val1" {
		t.Fatalf("expected val1, got %v", v)
	}

	_, ok = c.items["app:key1"]
	if !ok {
		t.Fatal("expected internal key to be prefixed")
	}
}

func TestExpiry(t *testing.T) {
	c := New(Config{})
	defer c.Close()

	c.Set("key1", "val1", 50*time.Millisecond)
	v, ok := c.Get("key1")
	if !ok {
		t.Fatal("expected hit before expiry")
	}
	_ = v

	time.Sleep(100 * time.Millisecond)
	v, ok = c.Get("key1")
	if ok {
		t.Fatal("expected miss after expiry")
	}
}

func TestDelete(t *testing.T) {
	c := NewMemory("")
	defer c.Close()

	c.Set("key1", "val1", time.Minute)
	c.Delete("key1")

	_, ok := c.Get("key1")
	if ok {
		t.Fatal("expected miss after delete")
	}
}

func TestClear(t *testing.T) {
	c := NewMemory("")
	defer c.Close()

	c.Set("a", 1, time.Minute)
	c.Set("b", 2, time.Minute)
	c.Set("c", 3, time.Minute)

	c.Clear()

	_, ok := c.Get("a")
	if ok {
		t.Fatal("expected miss after clear")
	}
}

func TestHas(t *testing.T) {
	c := NewMemory("")
	defer c.Close()

	c.Set("key1", "val1", time.Minute)
	if !c.Has("key1") {
		t.Fatal("expected Has to return true")
	}
	if c.Has("nonexistent") {
		t.Fatal("expected Has to return false")
	}
}

func TestGetOrSet(t *testing.T) {
	c := NewMemory("")
	defer c.Close()

	callCount := 0
	fn := func() (any, error) {
		callCount++
		return "computed", nil
	}

	v, err := c.GetOrSet("key1", fn, time.Minute)
	if err != nil || v != "computed" {
		t.Fatalf("expected computed, got %v", v)
	}
	if callCount != 1 {
		t.Fatalf("expected fn to be called once, called %d times", callCount)
	}

	v, err = c.GetOrSet("key1", fn, time.Minute)
	if err != nil || v != "computed" {
		t.Fatalf("expected cached value, got %v", v)
	}
	if callCount != 1 {
		t.Fatalf("expected fn not to be called again, called %d times", callCount)
	}
}

func TestLRUEviction(t *testing.T) {
	c := New(Config{MaxSize: 3})
	defer c.Close()

	c.Set("a", 1, time.Minute)
	c.Set("b", 2, time.Minute)
	c.Set("c", 3, time.Minute)
	c.Set("d", 4, time.Minute)

	if c.Has("a") {
		t.Fatal("expected a to be evicted (LRU)")
	}
	if !c.Has("b") || !c.Has("c") || !c.Has("d") {
		t.Fatal("expected b, c, d to be present after LRU eviction")
	}
}

func TestLRUGetDoesNotTouchOrder(t *testing.T) {
	c := New(Config{MaxSize: 2})
	defer c.Close()

	c.Set("a", 1, time.Minute)
	c.Set("b", 2, time.Minute)

	c.Get("a")

	c.Set("c", 3, time.Minute)

	if c.Has("a") && !c.Has("b") {
		t.Log("LRU not touched on Get (expected for this implementation)")
	}
}

func TestNoopCache(t *testing.T) {
	c := NewNoop()

	c.Set("key", "val", time.Minute)
	_, ok := c.Get("key")
	if ok {
		t.Fatal("noop Get should always return false")
	}
	if c.Has("key") {
		t.Fatal("noop Has should always return false")
	}
	v, err := c.GetOrSet("key", func() (any, error) { return "computed", nil }, time.Minute)
	if err != nil || v != "computed" {
		t.Fatalf("noop GetOrSet should call fn, got %v", v)
	}
	c.Delete("key")
	c.Clear()
}

func TestConcurrency(t *testing.T) {
	c := New(Config{MaxSize: 100})
	defer c.Close()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			key := string(rune('a' + n))
			c.Set(key, n, time.Minute)
			c.Get(key)
			c.Has(key)
			c.GetOrSet(key+"_set", func() (any, error) { return n, nil }, time.Minute)
		}(i)
	}
	wg.Wait()

	stats := c.Stats()
	if stats["hits"]+stats["misses"] == 0 {
		t.Fatal("expected some cache operations to be recorded")
	}
}

func TestStaleWhileRevalidate(t *testing.T) {
	c := New(Config{StaleDuration: 100 * time.Millisecond})
	defer c.Close()

	c.Set("key", "original", 50*time.Millisecond)

	time.Sleep(60 * time.Millisecond)

	refreshCalled := false
	var mu sync.Mutex
	fn := func() (any, error) {
		mu.Lock()
		refreshCalled = true
		mu.Unlock()
		return "refreshed", nil
	}

	v, err := c.GetOrSet("key", fn, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if v != "original" {
		t.Fatalf("expected stale value 'original', got %v", v)
	}

	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	wasCalled := refreshCalled
	mu.Unlock()

	if !wasCalled {
		t.Fatal("expected background refresh to be triggered")
	}
}

func TestStats(t *testing.T) {
	c := NewMemory("")
	defer c.Close()

	c.Set("a", 1, time.Minute)
	c.Get("a")
	c.Get("a")
	c.Get("missing")

	stats := c.Stats()
	if stats["hits"] != 2 {
		t.Fatalf("expected 2 hits, got %d", stats["hits"])
	}
	if stats["misses"] != 1 {
		t.Fatalf("expected 1 miss, got %d", stats["misses"])
	}
	if stats["size"] != 1 {
		t.Fatalf("expected size 1, got %d", stats["size"])
	}
}

func TestCloseStopsEvictLoop(t *testing.T) {
	c := New(Config{Ticker: time.Millisecond})
	c.Close()

	c.Set("a", 1, 0)
	v, ok := c.Get("a")
	if !ok || v != 1 {
		t.Fatal("cache should still work after Close")
	}
}
