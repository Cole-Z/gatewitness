package main

import (
	"os"

	"github.com/Cole-Z/gatewitness/internal/cli"
)

// version is overridden via -ldflags at release time.
var version = "0.1.0"

func main() {
	cli.Version = version
	os.Exit(cli.Execute(os.Args[1:]))
}
