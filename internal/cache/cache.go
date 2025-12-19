package cache

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

const (
	DefaultCacheTTL = 5 * time.Minute
	cacheDir        = ".caching-proxy-cache"
)

var (
	once     sync.Once
	instance Cache
)

func GetCache() Cache {
	once.Do(func() {
		instance = NewMemoryCache()
	})
	return instance
}

func Clear() error {
	GetCache().Clear()
	
	if err := os.RemoveAll(cacheDir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to clear disk cache: %w", err)
	}
	
	return nil
}

func GenerateCacheKey(req *http.Request) (CacheKey, error) {
	key := CacheKey{
		Method: req.Method,
		URL:    req.URL.String(),
	}
	
	if req.Body != nil && (req.Method == "POST" || req.Method == "PUT" || req.Method == "PATCH") {
		bodyBytes, err := io.ReadAll(req.Body)
		if err != nil {
			return key, fmt.Errorf("failed to read request body: %w", err)
		}
		req.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		key.Body = hashBody(bodyBytes)
	}
	
	return key, nil
}

func hashBody(body []byte) string {
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:])
}
