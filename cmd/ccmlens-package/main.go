package main

import (
	"os"

	"github.com/hajekt2/ccmlens/internal/packagecli"
)

func main() {
	os.Exit(packagecli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
