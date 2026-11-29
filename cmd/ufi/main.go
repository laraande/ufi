// Command ufi is a read-only explorer for a UniFi network.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/laraande/ufi/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Execute(ctx, cli.DefaultApp(), os.Args[1:])
	stop()
	os.Exit(code)
}
