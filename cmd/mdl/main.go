// Command mdl is the entry point; all logic lives in internal/cli.
package main

import (
	"os"

	"mdl/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
