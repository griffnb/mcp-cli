package cli

import (
	"os"
	"time"

	"github.com/griffnb/mcp-cli/internal/daemon"
	"github.com/griffnb/mcp-cli/internal/output"
	"github.com/spf13/cobra"
)

func newDaemonCommand(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Manage the background session daemon",
	}

	var idle time.Duration
	run := &cobra.Command{
		Use:    "run",
		Short:  "Run the daemon in the foreground (used internally for spawning)",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			d := idle
			if d == 0 {
				d = a.set.DaemonIdle
			}
			retryMS := int64(a.set.RetryDelay / time.Millisecond)
			return daemon.Serve(d, a.set.MaxRetries, retryMS)
		},
	}
	run.Flags().DurationVar(&idle, "idle", 0, "idle timeout before the daemon exits (default from MCP_DAEMON_TIMEOUT)")

	start := &cobra.Command{
		Use:   "start",
		Short: "Start the daemon if it is not already running",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			exe, err := os.Executable()
			if err != nil {
				return output.Coded(output.CodeClient, err)
			}
			if _, err := daemon.Ensure(exe, a.set.DaemonIdle); err != nil {
				return output.Coded(output.CodeNetwork, err)
			}
			a.Printer().Line("daemon running")
			return nil
		},
	}

	stop := &cobra.Command{
		Use:   "stop",
		Short: "Stop the running daemon",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			client, err := daemon.Connect()
			if err != nil {
				a.Printer().Line("daemon not running")
				return nil
			}
			if err := client.Shutdown(); err != nil {
				return output.Coded(output.CodeNetwork, err)
			}
			a.Printer().Line("daemon stopped")
			return nil
		},
	}

	status := &cobra.Command{
		Use:   "status",
		Short: "Report whether the daemon is running",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			p := a.Printer()
			if _, err := daemon.Connect(); err != nil {
				p.Line("stopped")
				return nil
			}
			p.Linef("running (socket: %s)", daemon.SocketPath())
			return nil
		},
	}

	cmd.AddCommand(run, start, stop, status)
	return cmd
}
