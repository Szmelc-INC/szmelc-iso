// szmelc-iso — config-driven archiso toolkit: CLI, TUI and config engine in
// one binary. See `szmelc-iso docs`.
package main

import (
	"os"

	"github.com/Szmelc-INC/szmelc-iso/internal/cli"
)

var version = "dev"

func main() {
	cli.Version = version
	os.Exit(cli.Execute(os.Args[1:]))
}
