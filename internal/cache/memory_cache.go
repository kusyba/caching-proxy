package cache

import (
	"sync"
	"time"
)

type MemoryCache struct {
	mu          sync.RWMutex
	store       map[CacheKey]*cacheEntry
	lru         *lruList
	maxSize     int64
	currentSize int64
	stats       CacheStats
}

type cacheEntry struct {
	key        CacheKey
	response   *CachedResponse
	listElem   *listElement
}

type listElement struct {
	entry *cacheEntry
	prev  *listElement
	next  *listElement
}

type lruList struct {
	head *listElement
	tail *listElement
	size int
}

func NewMemoryCache() *MemoryCache {
	return &MemoryCache{
		store:   make(map[CacheKey]*cacheEntry),
		lru:     &lruList{},
		maxSize: 100 * 1024 * 1024,
	}
}

func (c *MemoryCache) Get(key CacheKey) (*CachedResponse, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	entry, exists := c.store[key]
	if !exists {
		c.stats.Misses++
		return nil, false
	}
	
	if time.Now().After(entry.response.ExpiresAt) {
		c.removeEntry(entry)
		c.stats.Misses++
		c.stats.EvictedCount++
		return nil, false
	}
	
	c.lru.moveToFront(entry.listElem)
	c.stats.Hits++
	
	return entry.response, true
}

func (c *MemoryCache) Set(key CacheKey, response *CachedResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if c.maxSize > 0 && c.currentSize+int64(response.Size) > c.maxSize {
		c.evict(int64(response.Size))
	}
	
	if existing, exists := c.store[key]; exists {
		c.removeEntry(existing)
	}
	
	entry := &cacheEntry{
		key:      key,
		response: response,
	}
	
	listElem := &listElement{entry: entry}
	c.lru.addToFront(listElem)
	entry.listElem = listElem
	
	c.store[key] = entry
	c.currentSize += int64(response.Size)
	c.stats.Entries = len(c.store)
}

func (c *MemoryCache) Delete(key CacheKey) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if entry, exists := c.store[key]; exists {
		c.removeEntry(entry)
	}
}

func (c *MemoryCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	c.store = make(map[CacheKey]*cacheEntry)
	c.lru = &lruList{}
	c.currentSize = 0
	c.stats = CacheStats{}
}

func (c *MemoryCache) Stats() CacheStats {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	stats := c.stats
	stats.Entries = len(c.store)
	stats.TotalSize = c.currentSize
	
	return stats
}

func (c *MemoryCache) removeEntry(entry *cacheEntry) {
	if entry.listElem != nil {
		c.lru.remove(entry.listElem)
	}
	
	delete(c.store, entry.key)
	c.currentSize -= int64(entry.response.Size)
	c.stats.Entries = len(c.store)
}

func (c *MemoryCache) evict(neededSize int64) {
	for c.currentSize+neededSize > c.maxSize && c.lru.tail != nil {
		oldestElem := c.lru.removeTail()
		if oldestElem != nil && oldestElem.entry != nil {
			c.removeEntry(oldestElem.entry)
			c.stats.EvictedCount++
		}
	}
}

func (l *lruList) addToFront(elem *listElement) {
	if l.head == nil {
		l.head = elem
		l.tail = elem
	} else {
		elem.next = l.head
		l.head.prev = elem
		l.head = elem
	}
	l.size++
}

func (l *lruList) moveToFront(elem *listElement) {
	if elem == l.head {
		return
	}
	
	l.remove(elem)
	l.addToFront(elem)
}

func (l *lruList) remove(elem *listElement) {
	if elem == nil {
		return
	}
	
	if elem.prev != nil {
		elem.prev.next = elem.next
	}
	if elem.next != nil {
		elem.next.prev = elem.prev
	}
	
	if elem == l.head {
		l.head = elem.next
	}
	if elem == l.tail {
		l.tail = elem.prev
	}
	
	elem.prev = nil
	elem.next = nil
	l.size--
}

func (l *lruList) removeTail() *listElement {
	if l.tail == nil {
		return nil
	}
	
	tail := l.tail
	l.remove(tail)
	return tail
}
