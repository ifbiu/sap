package main

import (
	"os"

	"github.com/candide/sap/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args, os.Stdout, os.Stderr))
}
