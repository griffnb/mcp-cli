package cli

import (
	"github.com/griffnb/mcp-cli/internal/config"
	"github.com/griffnb/mcp-cli/internal/mcpclient"
	"github.com/griffnb/mcp-cli/internal/output"
	"github.com/spf13/cobra"
)

func newLoginCommand(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "login <server>",
		Short: "Authenticate to a remote MCP server via OAuth (browser)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := a.remoteServer(args[0])
			if err != nil {
				return err
			}
			flow, err := mcpclient.LoginFlow(s, a.noBrowser, logStderr)
			if err != nil {
				return output.Coded(output.CodeClient, err)
			}
			ctx, cancel := a.timeoutContext()
			defer cancel()
			if _, err := flow.Login(ctx); err != nil {
				return output.Coded(output.CodeNetwork, err)
			}
			return nil
		},
	}
}

func newLogoutCommand(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "logout <server>",
		Short: "Delete stored OAuth tokens for a server",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := a.remoteServer(args[0])
			if err != nil {
				return err
			}
			if err := mcpclient.Logout(s); err != nil {
				return output.Coded(output.CodeClient, err)
			}
			a.Printer().Linef("Logged out of %s.", s.Name)
			return nil
		},
	}
}

func newAuthCommand(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Inspect authentication state",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "status [server]",
		Short: "Show token status for one or all servers",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cfg, err := a.Config()
			if err != nil {
				return err
			}
			names := cfg.Names()
			if len(args) == 1 {
				if _, ok := cfg.Get(args[0]); !ok {
					return output.Coded(output.CodeClient, errUnknownServer(args[0]))
				}
				names = []string{args[0]}
			}
			return a.runAuthStatus(cfg, names)
		},
	})
	return cmd
}

type authStatusRow struct {
	Server string `json:"server"`
	Status string `json:"status"`
}

func (a *app) runAuthStatus(cfg *config.Config, names []string) error {
	rows := make([]authStatusRow, 0, len(names))
	for _, name := range names {
		s, _ := cfg.Get(name)
		status, err := mcpclient.AuthStatus(s)
		if err != nil {
			status = "error: " + err.Error()
		}
		rows = append(rows, authStatusRow{Server: name, Status: status})
	}
	p := a.Printer()
	if p.JSONMode() {
		return p.JSON(rows)
	}
	for _, r := range rows {
		p.Linef("%s\t%s", p.Cyan(r.Server), r.Status)
	}
	return nil
}

// remoteServer looks up a server by name and requires it to be remote.
func (a *app) remoteServer(name string) (*config.Server, error) {
	cfg, err := a.Config()
	if err != nil {
		return nil, err
	}
	s, ok := cfg.Get(name)
	if !ok {
		return nil, output.Coded(output.CodeClient, errUnknownServer(name))
	}
	if !s.IsRemote() {
		return nil, output.Coded(output.CodeClient, errStdioNoAuth(name))
	}
	return s, nil
}
