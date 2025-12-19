package cache

import (
	"net/http"
	"time"
)

type CachedResponse struct {
	Status     string
	StatusCode int
	Headers    http.Header
	Body       []byte
	CachedAt   time.Time
	ExpiresAt  time.Time
	Size       int
}

type CacheKey struct {
	Method string
	URL    string
	Body   string
}

type CacheStats struct {
	Hits         int64
	Misses       int64
	Entries      int
	TotalSize    int64
	EvictedCount int64
}

type Cache interface {
	Get(key CacheKey) (*CachedResponse, bool)
	Set(key CacheKey, response *CachedResponse)
	Delete(key CacheKey)
	Clear()
	Stats() CacheStats
}
