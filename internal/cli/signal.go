package cli

import (
	"context"
	"os"
	"os/signal"
)

// signalContext cancels a benchmark run on the first interrupt.
func signalContext() context.Context {
	ctx, _ := signal.NotifyContext(context.Background(), os.Interrupt)
	return ctx
}
