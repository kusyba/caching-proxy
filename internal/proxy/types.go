package proxy

import "time"

type ProxyConfig struct {
	OriginURL string
	Port      int
}

type RequestInfo struct {
	Method     string
	URL        string
	StatusCode int
	Duration   time.Duration
	CacheHit   bool
}
