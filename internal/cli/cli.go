// Package cli wires the cobra command tree and shares config/session plumbing
// across commands.
package cli

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/griffnb/mcp-cli/internal/backend"
	"github.com/griffnb/mcp-cli/internal/config"
	"github.com/griffnb/mcp-cli/internal/daemon"
	"github.com/griffnb/mcp-cli/internal/mcpclient"
	"github.com/griffnb/mcp-cli/internal/output"
	"github.com/griffnb/mcp-cli/internal/settings"
	"github.com/spf13/cobra"
)

// app holds process-wide flags and lazily-loaded config.
type app struct {
	configPath string
	jsonMode   bool
	noBrowser  bool

	set settings.Settings
	cfg *config.Config
	out *output.Printer
	be  backend.Backend
}

// logStderr writes auth/progress messages to stderr so stdout stays clean.
func logStderr(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
}

// Config loads (once) and returns the merged server config.
func (a *app) Config() (*config.Config, error) {
	if a.cfg != nil {
		return a.cfg, nil
	}
	override := a.configPath
	if override == "" {
		override = os.Getenv("MCP_CONFIG_PATH")
	}
	cwd, _ := os.Getwd()
	cfg, err := config.Load(override, cwd, a.set.StrictEnv)
	if err != nil {
		return nil, output.Coded(output.CodeClient, err)
	}
	a.cfg = cfg
	return cfg, nil
}

// Printer returns the output printer.
func (a *app) Printer() *output.Printer {
	if a.out == nil {
		a.out = output.NewPrinter(a.jsonMode)
	}
	return a.out
}

// timeoutContext returns a context bounded by the global MCP_TIMEOUT budget.
func (a *app) timeoutContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), a.set.Timeout)
}

// Backend returns the execution backend: the unified daemon when available
// (and not disabled), otherwise a direct in-process pool. The daemon is always
// non-interactive, so interactive login is handled separately by ensureAuth.
func (a *app) Backend() backend.Backend {
	if a.be != nil {
		return a.be
	}
	retryMS := int64(a.set.RetryDelay / time.Millisecond)
	if !a.set.NoDaemon {
		if exe, err := os.Executable(); err == nil {
			if c, err := daemon.Ensure(exe, a.set.DaemonIdle); err == nil {
				a.be = c
				return a.be
			}
		}
		// fall through to direct mode on spawn/dial failure
	}
	a.be = backend.NewPool(false, a.noBrowser, a.set.MaxRetries, retryMS, logStderr)
	return a.be
}

// closeBackend releases the backend (the daemon keeps running; only the client
// connection or the local pool is closed).
func (a *app) closeBackend() {
	if a.be != nil {
		a.be.Close()
	}
}

// ensureAuth performs a foreground interactive login when the target remote
// server needs OAuth and has no usable token. This makes auto-login work even
// though the daemon itself is non-interactive: the token lands on disk and the
// daemon reads it. A valid or refreshable token is left to the backend.
func (a *app) ensureAuth(ctx context.Context, s *config.Server) error {
	if !s.IsRemote() {
		return nil
	}
	switch s.AuthMode() {
	case config.AuthNone, config.AuthHeader:
		return nil
	}
	status, err := mcpclient.AuthStatus(s)
	if err != nil {
		return nil // best-effort; let the call surface a real error
	}
	switch status {
	case "valid", "expired (refreshable)":
		return nil
	}
	flow, err := mcpclient.LoginFlow(s, a.noBrowser, logStderr)
	if err != nil {
		return output.Coded(output.CodeClient, err)
	}
	if _, err := flow.Login(ctx); err != nil {
		return output.Coded(output.CodeNetwork, err)
	}
	return nil
}

// NewRootCommand builds the full command tree.
func NewRootCommand(version string) *cobra.Command {
	mcpclient.Version = version
	a := &app{set: settings.Load()}

	root := newListCommand(a) // root with no args lists servers
	root.Use = "mcp-cli"
	root.Short = "Portable Go gateway to MCP servers"
	root.Version = version
	root.SilenceUsage = true
	root.SilenceErrors = true
	root.PersistentPostRun = func(*cobra.Command, []string) { a.closeBackend() }

	root.PersistentFlags().StringVarP(&a.configPath, "config", "c", "", "path to an MCP config file (overrides .mcp.json/~/.claude.json)")
	root.PersistentFlags().BoolVar(&a.jsonMode, "json", false, "emit raw JSON for piping to jq")
	root.PersistentFlags().BoolVar(&a.noBrowser, "no-browser", false, "print the auth URL instead of opening a browser")

	// `list` as an explicit subcommand too, so both `mcp-cli` and `mcp-cli list` work.
	list := newListCommand(a)
	list.Use = "list"

	root.AddCommand(
		list,
		newInfoCommand(a),
		newGrepCommand(a),
		newCallCommand(a),
		newLoginCommand(a),
		newLogoutCommand(a),
		newAuthCommand(a),
		newDaemonCommand(a),
	)
	return root
}
