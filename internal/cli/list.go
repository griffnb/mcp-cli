package cli

import (
	"context"

	"github.com/griffnb/mcp-cli/internal/config"
	"github.com/griffnb/mcp-cli/internal/proto"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"
)

// serverListing is the JSON/human shape for a server in `list`.
type serverListing struct {
	Name      string   `json:"name"`
	Transport string   `json:"transport"`
	Target    string   `json:"target"`
	Tools     []string `json:"tools,omitempty"`
	Error     string   `json:"error,omitempty"`
}

func newListCommand(a *app) *cobra.Command {
	return &cobra.Command{
		Short: "List configured MCP servers and their tools",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := a.Config()
			if err != nil {
				return err
			}
			ctx, cancel := a.timeoutContext()
			defer cancel()
			return a.runList(ctx, cfg)
		},
	}
}

func (a *app) runList(ctx context.Context, cfg *config.Config) error {
	names := cfg.Names()
	listings := make([]serverListing, len(names))

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(a.set.Concurrency)
	for i, name := range names {
		g.Go(func() error {
			s, _ := cfg.Get(name)
			listings[i] = a.listServer(gctx, s)
			return nil
		})
	}
	_ = g.Wait()

	p := a.Printer()
	if p.JSONMode() {
		return p.JSON(listings)
	}
	for _, l := range listings {
		p.Linef("%s %s", p.Bold(p.Cyan(l.Name)), p.Dim("("+l.Transport+" → "+l.Target+")"))
		if l.Error != "" {
			p.Linef("  %s %s", p.Yellow("error:"), l.Error)
			continue
		}
		if len(l.Tools) == 0 {
			p.Line(p.Dim("  (no tools)"))
			continue
		}
		for _, t := range l.Tools {
			p.Linef("  %s", t)
		}
	}
	return nil
}

// listServer lists one server's tools via the backend. Errors are captured
// per-server so one bad server doesn't fail the whole listing.
func (a *app) listServer(ctx context.Context, s *config.Server) serverListing {
	l := serverListing{Name: s.Name, Transport: transportLabel(s), Target: targetLabel(s)}
	tools, err := a.Backend().ListTools(ctx, s)
	if err != nil {
		l.Error = err.Error()
		return l
	}
	l.Tools = toolNames(tools)
	return l
}

func toolNames(tools []proto.Tool) []string {
	names := make([]string, len(tools))
	for i, t := range tools {
		names[i] = t.Name
	}
	return names
}

func transportLabel(s *config.Server) string {
	if s.IsRemote() {
		return "http"
	}
	return "stdio"
}

func targetLabel(s *config.Server) string {
	if s.IsRemote() {
		return s.URL
	}
	return s.Command
}
