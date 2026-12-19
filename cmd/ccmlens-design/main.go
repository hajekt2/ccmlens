package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/cli"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/version"
)

func main() {
	info := version.Info{
		Version: buildinfo.Version,
		Commit:  buildinfo.Commit,
		BuiltAt: buildinfo.Date,
		Drivers: database.SupportedDrivers(),
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	root := cli.NewRootCommand(info)
	root.SetContext(ctx)
	// ExecuteC hands back the command that actually ran, which is what lets a
	// failure report the command path and honour that command's output format.
	executed, err := root.ExecuteC()
	if err != nil {
		os.Exit(cli.ReportError(os.Stderr, executed, err, info, os.Args[1:]))
	}
}
