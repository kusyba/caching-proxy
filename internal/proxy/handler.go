package proxy

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"caching-proxy/internal/cache"
)

type ProxyHandler struct {
	originURL    *url.URL
	reverseProxy *httputil.ReverseProxy
	cache        cache.Cache
	maxBodySize  int
}

func NewProxyHandler(originURL string, cache cache.Cache, maxBodySize int) (*ProxyHandler, error) {
	parsedURL, err := url.Parse(originURL)
	if err != nil {
		return nil, fmt.Errorf("invalid origin URL: %v", err)
	}

	proxy := &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL.Scheme = parsedURL.Scheme
			req.URL.Host = parsedURL.Host
			req.Host = parsedURL.Host
			req.Header.Set("X-Forwarded-Host", req.Header.Get("Host"))
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("Proxy error: %v", err)
			http.Error(w, "Bad Gateway", http.StatusBadGateway)
		},
	}

	return &ProxyHandler{
		originURL:    parsedURL,
		reverseProxy: proxy,
		cache:        cache,
		maxBodySize:  maxBodySize,
	}, nil
}

func (p *ProxyHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	
	cacheKey, err := cache.GenerateCacheKey(r)
	if err != nil {
		log.Printf("Failed to generate cache key: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	
	if r.Method == http.MethodGet {
		if cachedResp, found := p.cache.Get(cacheKey); found {
			p.serveFromCache(w, cachedResp)
			log.Printf("CACHE HIT: %s %s - %d (%v)", 
				r.Method, r.URL.Path, cachedResp.StatusCode, time.Since(start))
			return
		}
	}
	
	p.serveFromOrigin(w, r, cacheKey, start)
}

func (p *ProxyHandler) serveFromCache(w http.ResponseWriter, cachedResp *cache.CachedResponse) {
	for key, values := range cachedResp.Headers {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	
	w.Header().Set("X-Cache", "HIT")
	w.Header().Set("X-Cache-Age", fmt.Sprintf("%.0f", time.Since(cachedResp.CachedAt).Seconds()))
	
	w.WriteHeader(cachedResp.StatusCode)
	w.Write(cachedResp.Body)
}

func (p *ProxyHandler) serveFromOrigin(w http.ResponseWriter, r *http.Request, cacheKey cache.CacheKey, start time.Time) {
	responseWriter := &responseCapturer{
		ResponseWriter: w,
		buffer:         &bytes.Buffer{},
		statusCode:     http.StatusOK,
	}
	
	originalModifyResponse := p.reverseProxy.ModifyResponse
	
	p.reverseProxy.ModifyResponse = func(resp *http.Response) error {
		if originalModifyResponse != nil {
			if err := originalModifyResponse(resp); err != nil {
				return err
			}
		}
		
		body, err := io.ReadAll(io.LimitReader(resp.Body, int64(p.maxBodySize)))
		if err != nil {
			return fmt.Errorf("failed to read response body: %v", err)
		}
		
		if p.shouldCacheResponse(resp, len(body)) {
			cachedResponse := &cache.CachedResponse{
				Status:     resp.Status,
				StatusCode: resp.StatusCode,
				Headers:    resp.Header.Clone(),
				Body:       body,
				CachedAt:   time.Now(),
				Size:       len(body),
			}
			
			if cachedResponse.ExpiresAt.IsZero() {
				cachedResponse.ExpiresAt = time.Now().Add(5 * time.Minute)
			}
			
			p.cache.Set(cacheKey, cachedResponse)
		}
		
		resp.Body = io.NopCloser(bytes.NewBuffer(body))
		responseWriter.statusCode = resp.StatusCode
		resp.Header.Set("X-Cache", "MISS")
		
		return nil
	}
	
	w.Header().Set("X-Cache", "MISS")
	p.reverseProxy.ServeHTTP(responseWriter, r)
	
	p.reverseProxy.ModifyResponse = originalModifyResponse
	
	log.Printf("CACHE MISS: %s %s - %d (%v)", 
		r.Method, r.URL.Path, responseWriter.statusCode, time.Since(start))
}

func (p *ProxyHandler) shouldCacheResponse(resp *http.Response, bodySize int) bool {
	if resp.Request.Method != http.MethodGet {
		return false
	}
	
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false
	}
	
	if bodySize > p.maxBodySize {
		return false
	}
	
	cacheControl := resp.Header.Get("Cache-Control")
	if cacheControl == "no-store" || cacheControl == "no-cache" {
		return false
	}
	
	return true
}

type responseCapturer struct {
	http.ResponseWriter
	buffer     *bytes.Buffer
	statusCode int
}

func (rc *responseCapturer) WriteHeader(statusCode int) {
	rc.statusCode = statusCode
	rc.ResponseWriter.WriteHeader(statusCode)
}

func (rc *responseCapturer) Write(b []byte) (int, error) {
	rc.buffer.Write(b)
	return rc.ResponseWriter.Write(b)
}

func (rc *responseCapturer) Header() http.Header {
	return rc.ResponseWriter.Header()
}

var _ http.Handler = (*ProxyHandler)(nil)
