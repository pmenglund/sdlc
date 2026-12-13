// sdlc-worker is the internal entry point for the offline verifier image.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/pmenglund/sdlc/internal/worker"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := worker.Serve(ctx, os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
