// Command znlive is the live layer: `znlive serve` is the daemon and every other subcommand is a client.
package main

import (
	"os"

	"znile/internal/livecmd"
)

// build is stamped by the build with -ldflags -X main.build=<id>.
var build = "dev"

func main() {
	os.Exit(livecmd.RunLive(os.Args[1:], livecmd.Options{Version: build}))
}
