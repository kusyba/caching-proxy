package server

import (
	"caching-proxy/internal/cache"
	"caching-proxy/internal/proxy"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type Server struct {
	config *Config
	server *http.Server
	cache  cache.Cache
}

type Metrics struct {
	Requests    int64
	CacheHits   int64
	CacheMisses int64
	Errors      int64
	TotalBytes  int64
}

func New(config *Config) *Server {
	return &Server{
		config: config,
		cache:  cache.GetCache(),
	}
}

func (s *Server) Start(ctx context.Context) error {
	handler, err := proxy.NewProxyHandler(
		s.config.OriginURL,
		s.cache,
		s.config.MaxBodySize,
	)
	if err != nil {
		return fmt.Errorf("Ошибка создания прокси сервера: %w", err)
	}
	
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.healthHandler)

	if s.config.EnableMetrics {
		mux.HandleFunc("/metrics", s.metricsHandler)
		mux.HandleFunc("/cache-stats", s.cacheStatsHandler)
	}
	
	proxyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r)
	})
	
	mainHandler := s.withMiddleware(proxyHandler)
	mux.Handle("/", mainHandler)

	s.server = &http.Server{
		Addr:         fmt.Sprintf(":%d", s.config.Port),
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		fmt.Printf("Сервер работает на http://localhost:%d\n", s.config.Port)
		fmt.Printf("Проксирование запроса: %s\n", s.config.OriginURL)
		if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverErr <- err
		}
	}()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-ctx.Done():
		fmt.Println("Получен сигнал завершения")
		return s.shutdown()
	case sig := <-sigChan:
		fmt.Printf("Получен сигнал: %v\n", sig)
		return s.shutdown()
	case err := <-serverErr:
		return fmt.Errorf("Ошибка сервера: %w", err)
	}
}

func (s *Server) withMiddleware(h http.Handler) http.Handler {
	h = proxy.LoggerMiddleware(h)
	h = s.recoverMiddleware(h)
	return h
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				fmt.Printf("Panic recovered: %v\n", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, req)
	})
}

func (s *Server) healthHandler(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Метод не найден", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"status": "healthy", "timestamp": "%s"}`, time.Now().Format(time.RFC3339))
}

func (s *Server) metricsHandler(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Метод не найден", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"status": "metrics_endpoint", "message": "Metrics collection enabled"}`)
}

func (s *Server) cacheStatsHandler(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Метод не найден", http.StatusMethodNotAllowed)
		return
	}

	stats := s.cache.Stats()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	fmt.Fprintf(w, `{
		"hits": %d,
		"misses": %d,
		"entries": %d,
		"total_size": %d,
		"evicted_count": %d,
		"hit_rate": %.2f
	}`,
		stats.Hits,
		stats.Misses,
		stats.Entries,
		stats.TotalSize,
		stats.EvictedCount,
		float64(stats.Hits)/float64(stats.Hits+stats.Misses+1),
	)
}

func (s *Server) shutdown() error {
	fmt.Println("Корректное завершение работы сервера")

	ctx, cancel := context.WithTimeout(context.Background(), s.config.ShutdownTimeout)
	defer cancel()

	if err := s.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("не удалось завершить работу сервера: %w", err)
	}

	fmt.Println("Работа сервера завершена")
	return nil
}
