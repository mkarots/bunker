package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

func run(ctx context.Context, out io.Writer) error {
	if _, err := fmt.Fprintln(out, "bunkerd: ready (press Ctrl+C to stop)"); err != nil {
		return err
	}
	<-ctx.Done()
	if _, err := fmt.Fprintln(out, "bunkerd: shutting down"); err != nil {
		return err
	}
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "bunkerd: %v\n", err)
		os.Exit(1)
	}
}
