// Command lumadeck-screenctl controls the screen service.
package main

import (
	"context"
	"os"

	"github.com/atamanahmet/lumadeck-screen/internal/cli"
)

func main() {
	os.Exit(cli.Run(context.Background(), os.Args[1:], os.Getenv("XDG_RUNTIME_DIR"), os.Stdout, os.Stderr))
}
