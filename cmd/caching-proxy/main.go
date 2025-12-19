package main

import (
	"context"
	"os"

	"caching-proxy/internal/app"
)

func main() {
	ctx := context.Background()
	application := app.NewApplication()
	
	if err := application.Run(ctx, os.Args); err != nil {
		os.Exit(1)
	}
}
