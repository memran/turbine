package cache

import (
	"container/heap"
	"container/list"
	"context"
	"sync"
	"sync/atomic"
	"time"
)

type Cache interface {
	Get(key string) (any, bool)
	Set(key string, value any, ttl time.Duration)
	Delete(key string)
	Clear()
	Has(key string) bool
	GetOrSet(key string, fn func() (any, error), ttl time.Duration) (any, error)
}

type Config struct {
	MaxSize       int
	Prefix        string
	Ticker        time.Duration
	StaleDuration time.Duration
}

type item struct {
	key        string
	value      any
	expiresAt  time.Time
	staleAt    time.Time
	heapIndex  int
	lruElement *list.Element
}

func (i *item) expired() bool {
	return !i.expiresAt.IsZero() && time.Now().After(i.expiresAt)
}

func (i *item) isStale() bool {
	return !i.staleAt.IsZero() && time.Now().After(i.staleAt)
}

type expHeap []*item

func (h expHeap) Len() int           { return len(h) }
func (h expHeap) Less(i, j int) bool { return h[i].expiresAt.Before(h[j].expiresAt) }
func (h expHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i]; h[i].heapIndex = i; h[j].heapIndex = j }
func (h *expHeap) Push(x any)        { it := x.(*item); it.heapIndex = len(*h); *h = append(*h, it) }
func (h *expHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	old[n-1] = nil
	it.heapIndex = -1
	*h = old[:n-1]
	return it
}

type lruEntry struct {
	key  string
	item *item
}

type MemoryCache struct {
	mu         sync.RWMutex
	items      map[string]*item
	expHeap    expHeap
	lruList    *list.List
	lruMap     map[string]*list.Element
	config     Config
	cancel     context.CancelFunc
	hits       atomic.Int64
	misses     atomic.Int64
	cacheSize  atomic.Int64
	refreshing sync.Map
}

func NewMemory(prefix string) *MemoryCache {
	// Bound the in-memory cache and enable background expiry: the previous
	// zero-value config meant no size limit and no eviction goroutine.
	return New(Config{Prefix: prefix, MaxSize: 10000, Ticker: time.Minute})
}

func New(cfg Config) *MemoryCache {
	c := &MemoryCache{
		items:   make(map[string]*item),
		lruList: list.New(),
		lruMap:  make(map[string]*list.Element),
		config:  cfg,
	}
	heap.Init(&c.expHeap)
	if cfg.Ticker > 0 {
		ctx, cancel := context.WithCancel(context.Background())
		c.cancel = cancel
		go c.evictLoop(ctx)
	}
	return c
}

func (c *MemoryCache) Close() {
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
}

func (c *MemoryCache) Stats() map[string]int64 {
	return map[string]int64{
		"hits":   c.hits.Load(),
		"misses": c.misses.Load(),
		"size":   c.cacheSize.Load(),
	}
}

func (c *MemoryCache) prefixed(key string) string {
	if c.config.Prefix == "" {
		return key
	}
	return c.config.Prefix + key
}

func (c *MemoryCache) Get(key string) (any, bool) {
	pk := c.prefixed(key)

	c.mu.RLock()
	it, ok := c.items[pk]
	if !ok || it.expired() {
		c.mu.RUnlock()
		c.misses.Add(1)
		return nil, false
	}
	// Copy the value while the lock is held: Set mutates it.value in place.
	val := it.value
	c.mu.RUnlock()
	c.hits.Add(1)
	return val, true
}

func (c *MemoryCache) Set(key string, value any, ttl time.Duration) {
	pk := c.prefixed(key)
	now := time.Now()

	var expiresAt time.Time
	if ttl > 0 {
		expiresAt = now.Add(ttl)
	}

	var staleAt time.Time
	if ttl > 0 && c.config.StaleDuration > 0 {
		staleAt = now.Add(ttl)
		expiresAt = now.Add(ttl + c.config.StaleDuration)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.lazyCleanup()

	if existing, ok := c.items[pk]; ok {
		existing.value = value
		existing.expiresAt = expiresAt
		existing.staleAt = staleAt
		c.heapUpdate(existing)
		c.lruList.MoveToFront(existing.lruElement)
		return
	}

	if c.config.MaxSize > 0 && len(c.items) >= c.config.MaxSize {
		c.evictOne()
	}

	it := &item{
		key:       pk,
		value:     value,
		expiresAt: expiresAt,
		staleAt:   staleAt,
		heapIndex: -1,
	}
	it.lruElement = c.lruList.PushFront(&lruEntry{key: pk, item: it})
	c.lruMap[pk] = it.lruElement
	c.items[pk] = it
	// Items without a TTL must stay out of the expiry heap: a zero time sorts
	// first and would permanently block cleanup of every later entry.
	if !expiresAt.IsZero() {
		heap.Push(&c.expHeap, it)
	}
	c.cacheSize.Add(1)
}

func (c *MemoryCache) heapUpdate(it *item) {
	switch {
	case it.expiresAt.IsZero():
		if it.heapIndex >= 0 {
			heap.Remove(&c.expHeap, it.heapIndex)
		}
	case it.heapIndex >= 0:
		heap.Fix(&c.expHeap, it.heapIndex)
	default:
		heap.Push(&c.expHeap, it)
	}
}

func (c *MemoryCache) Delete(key string) {
	pk := c.prefixed(key)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removeItem(c.items[pk])
}

func (c *MemoryCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = make(map[string]*item)
	c.expHeap = nil
	c.lruList.Init()
	c.lruMap = make(map[string]*list.Element)
	c.cacheSize.Store(0)
}

func (c *MemoryCache) Has(key string) bool {
	pk := c.prefixed(key)

	c.mu.RLock()
	it, ok := c.items[pk]
	if !ok {
		c.mu.RUnlock()
		return false
	}
	if it.expired() {
		c.mu.RUnlock()
		return false
	}
	c.mu.RUnlock()
	return true
}

func (c *MemoryCache) GetOrSet(key string, fn func() (any, error), ttl time.Duration) (any, error) {
	pk := c.prefixed(key)

	c.mu.RLock()
	it, ok := c.items[pk]
	if ok && !it.expired() {
		val := it.value
		stale := it.isStale() && c.config.StaleDuration > 0
		c.mu.RUnlock()
		if stale {
			c.refreshAsync(key, fn, ttl)
			return val, nil
		}
		c.hits.Add(1)
		return val, nil
	}
	c.mu.RUnlock()

	val, err := fn()
	if err != nil {
		return nil, err
	}
	c.Set(key, val, ttl)
	return val, nil
}

func (c *MemoryCache) refreshAsync(key string, fn func() (any, error), ttl time.Duration) {
	ch, loaded := c.refreshing.LoadOrStore(key, make(chan struct{}))
	if loaded {
		return
	}
	go func() {
		// A panic in a user-supplied loader must not take down the process.
		defer func() {
			if r := recover(); r != nil {
				c.refreshing.Delete(key)
			}
		}()
		val, err := fn()
		if err == nil {
			c.Set(key, val, ttl)
		}
		close(ch.(chan struct{}))
		c.refreshing.Delete(key)
	}()
}

func (c *MemoryCache) removeItem(it *item) {
	if it == nil {
		return
	}
	delete(c.items, it.key)
	delete(c.lruMap, it.key)
	if it.lruElement != nil {
		c.lruList.Remove(it.lruElement)
	}
	if it.heapIndex >= 0 && it.heapIndex < len(c.expHeap) {
		heap.Remove(&c.expHeap, it.heapIndex)
	}
	c.cacheSize.Add(-1)
}

func (c *MemoryCache) evictOne() {
	elem := c.lruList.Back()
	if elem == nil {
		return
	}
	entry := elem.Value.(*lruEntry)
	c.removeItem(entry.item)
}

func (c *MemoryCache) lazyCleanup() {
	for c.expHeap.Len() > 0 {
		it := c.expHeap[0]
		if !it.expired() {
			break
		}
		heap.Pop(&c.expHeap)
		delete(c.items, it.key)
		delete(c.lruMap, it.key)
		if it.lruElement != nil {
			c.lruList.Remove(it.lruElement)
		}
		c.cacheSize.Add(-1)
	}
}

func (c *MemoryCache) evictLoop(ctx context.Context) {
	ticker := time.NewTicker(c.config.Ticker)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.mu.Lock()
			c.lazyCleanup()
			c.mu.Unlock()
		}
	}
}

type NoopCache struct{}

func NewNoop() *NoopCache                                         { return &NoopCache{} }
func (c *NoopCache) Get(key string) (any, bool)                   { return nil, false }
func (c *NoopCache) Set(key string, value any, ttl time.Duration) {}
func (c *NoopCache) Delete(key string)                            {}
func (c *NoopCache) Clear()                                       {}
func (c *NoopCache) Has(key string) bool                          { return false }
func (c *NoopCache) GetOrSet(key string, fn func() (any, error), ttl time.Duration) (any, error) {
	return fn()
}
