// Command lumadeck-screenctl controls the screen service.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/atamanahmet/lumadeck-screen/internal/cli"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return cli.Run(ctx, os.Args[1:], os.Getenv("XDG_RUNTIME_DIR"), os.Stdout, os.Stderr)
}
