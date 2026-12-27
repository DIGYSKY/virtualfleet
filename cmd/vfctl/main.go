// Command VirtualFleet manages virtual machines and containers on a Linux host.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/DIGYSKY/virtualfleet/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// Once shutdown has started, a second signal kills the process right away.
	context.AfterFunc(ctx, stop)

	os.Exit(cli.Execute(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
