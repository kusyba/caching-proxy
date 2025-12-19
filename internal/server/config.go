package server

import "time"

type Config struct {
	Port            int
	OriginURL       string
	CacheTTL        time.Duration
	MaxBodySize     int
	ShutdownTimeout time.Duration
	EnableMetrics   bool
	LogLevel        string
}
