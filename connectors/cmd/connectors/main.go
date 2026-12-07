// Command connectors lists and adds the MCP connectors Claude Code can use. Standard library only.
package main

import (
	"os"

	"connectors/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
