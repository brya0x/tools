// Command grove manages a multi-repo workspace: a folder with grove.toml, cloned repos and branch
// folders (branches/<branch>/) holding one git worktree per repo. Standard library only.
package main

import (
	"os"

	"grove/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
