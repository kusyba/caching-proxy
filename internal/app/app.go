package app

import (
	"context"
	"flag"
	"fmt"
	"time"

	"caching-proxy/internal/cache"
	"caching-proxy/internal/server"
)

type Application struct {
	config *Config
}

type Config struct {
	Port            int
	OriginURL       string
	ClearCache      bool
	CacheTTL        time.Duration
	MaxBodySize     int
	ShutdownTimeout time.Duration
	EnableMetrics   bool
	LogLevel        string
}

func NewApplication() *Application {
	return &Application{}
}

func (a *Application) Run(ctx context.Context, args []string) error {
	config, err := a.parseFlags(args)
	if err != nil {
		return err
	}
	a.config = config

	return a.executeCommand(ctx)
}

func (a *Application) parseFlags(args []string) (*Config, error) {
	fs := flag.NewFlagSet("caching-proxy", flag.ContinueOnError)
	
	config := &Config{
		CacheTTL:        5 * time.Minute,
		MaxBodySize:     10 << 20,
		ShutdownTimeout: 10 * time.Second,
		LogLevel:        "info",
	}
	
	fs.IntVar(&config.Port, "port", 0, "Port to run the caching proxy server on")
	fs.StringVar(&config.OriginURL, "origin", "", "Origin server URL to forward requests to")
	fs.BoolVar(&config.ClearCache, "clear-cache", false, "Clear the cache")
	fs.DurationVar(&config.CacheTTL, "cache-ttl", config.CacheTTL, "Cache TTL duration")
	fs.IntVar(&config.MaxBodySize, "max-body-size", config.MaxBodySize, "Maximum response body size to cache")
	fs.DurationVar(&config.ShutdownTimeout, "shutdown-timeout", config.ShutdownTimeout, "Graceful shutdown timeout")
	fs.BoolVar(&config.EnableMetrics, "enable-metrics", false, "Enable metrics endpoint")
	fs.StringVar(&config.LogLevel, "log-level", config.LogLevel, "Log level (debug, info, warn, error)")
	
	fs.Usage = func() {
		a.printUsage(fs)
	}
	
	if err := fs.Parse(args[1:]); err != nil {
		return nil, err
	}
	
	return config, nil
}

func (a *Application) executeCommand(ctx context.Context) error {
	if a.config.ClearCache {
		return a.clearCache(ctx)
	}
	
	if a.config.Port == 0 || a.config.OriginURL == "" {
		a.printUsage(nil)
		return fmt.Errorf("port and origin are required for server mode")
	}
	
	return a.startServer(ctx)
}

func (a *Application) clearCache(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	
	if err := cache.Clear(); err != nil {
		return fmt.Errorf("failed to clear cache: %w", err)
	}
	
	fmt.Println("✅ Cache cleared successfully")
	return nil
}

func (a *Application) startServer(ctx context.Context) error {
	serverConfig := &server.Config{
		Port:            a.config.Port,
		OriginURL:       a.config.OriginURL,
		CacheTTL:        a.config.CacheTTL,
		MaxBodySize:     a.config.MaxBodySize,
		ShutdownTimeout: a.config.ShutdownTimeout,
		EnableMetrics:   a.config.EnableMetrics,
		LogLevel:        a.config.LogLevel,
	}
	
	srv := server.New(serverConfig)
	
	fmt.Printf("🚀 Starting caching proxy on port %d\n", a.config.Port)
	fmt.Printf("�� Forwarding to: %s\n", a.config.OriginURL)
	fmt.Printf("⚡ Cache TTL: %v\n", a.config.CacheTTL)
	fmt.Printf("📊 Metrics enabled: %v\n", a.config.EnableMetrics)
	
	return srv.Start(ctx)
}

func (a *Application) printUsage(fs *flag.FlagSet) {
	fmt.Println("📦 Caching Proxy Server")
	fmt.Println("\nUsage:")
	fmt.Println("  caching-proxy [command] [options]")
	fmt.Println("\nCommands:")
	fmt.Println("  --port <port> --origin <url>    Start proxy server")
	fmt.Println("  --clear-cache                   Clear cache")
	fmt.Println("\nOptions:")
	
	if fs != nil {
		fs.PrintDefaults()
	}
	
	fmt.Println("\nExamples:")
	fmt.Println("  caching-proxy --port 3000 --origin http://api.example.com")
	fmt.Println("  caching-proxy --port 8080 --origin http://localhost:8000 --cache-ttl 30m")
	fmt.Println("  caching-proxy --clear-cache")
}
