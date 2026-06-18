package cli

import (
	"context"
	"sync"

	"github.com/griffnb/mcp-cli/internal/config"
	"github.com/griffnb/mcp-cli/internal/glob"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"
)

// grepMatch is one server/tool hit.
type grepMatch struct {
	Server      string `json:"server"`
	Tool        string `json:"tool"`
	Description string `json:"description,omitempty"`
}

func newGrepCommand(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "grep <pattern>",
		Short: "Search tools across all servers by glob (*, ?, **)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pattern := args[0]
			cfg, err := a.Config()
			if err != nil {
				return err
			}
			ctx, cancel := a.timeoutContext()
			defer cancel()
			return a.runGrep(ctx, cfg, pattern)
		},
	}
}

func (a *app) runGrep(ctx context.Context, cfg *config.Config, pattern string) error {
	var (
		mu      sync.Mutex
		matches []grepMatch
	)

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(a.set.Concurrency)
	for _, name := range cfg.Names() {
		g.Go(func() error {
			s, _ := cfg.Get(name)
			tools, err := a.Backend().ListTools(gctx, s)
			if err != nil {
				return nil // skip unreachable servers in a cross-server search
			}
			mu.Lock()
			for _, t := range tools {
				if glob.Match(pattern, t.Name) {
					matches = append(matches, grepMatch{Server: name, Tool: t.Name, Description: firstLine(t.Description)})
				}
			}
			mu.Unlock()
			return nil
		})
	}
	_ = g.Wait()

	p := a.Printer()
	if p.JSONMode() {
		return p.JSON(matches)
	}
	for _, m := range matches {
		if m.Description != "" {
			p.Linef("%s %s", p.Cyan(m.Server+"/"+m.Tool), p.Dim("— "+m.Description))
		} else {
			p.Line(p.Cyan(m.Server + "/" + m.Tool))
		}
	}
	return nil
}
