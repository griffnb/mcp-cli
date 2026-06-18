// Command mcp-cli is a portable Go gateway to MCP servers for AI coding agents.
package main

import (
	"fmt"
	"os"

	"github.com/griffnb/mcp-cli/internal/cli"
	"github.com/griffnb/mcp-cli/internal/output"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	root := cli.NewRootCommand(version)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "mcp-cli: "+err.Error())
		os.Exit(output.ExitCode(err))
	}
}
