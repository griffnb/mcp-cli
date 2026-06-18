package cli

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/griffnb/mcp-cli/internal/output"
	"github.com/griffnb/mcp-cli/internal/proto"
	"github.com/spf13/cobra"
)

func newInfoCommand(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "info <server> [tool]",
		Short: "Show server details, or a tool's input schema",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			server, tool := parseServerTool(args)
			cfg, err := a.Config()
			if err != nil {
				return err
			}
			s, ok := cfg.Get(server)
			if !ok {
				return output.Coded(output.CodeClient, errUnknownServer(server))
			}
			ctx, cancel := a.timeoutContext()
			defer cancel()
			if err := a.ensureAuth(ctx, s); err != nil {
				return err
			}

			tools, err := a.Backend().ListTools(ctx, s)
			if err != nil {
				return output.Coded(output.CodeNetwork, err)
			}

			if tool != "" {
				for i := range tools {
					if tools[i].Name == tool {
						return a.printToolInfo(&tools[i])
					}
				}
				return output.Coded(output.CodeClient, fmt.Errorf("tool %q not found on server %q", tool, server))
			}

			instr, err := a.Backend().Instructions(ctx, s)
			if err != nil {
				return output.Coded(output.CodeNetwork, err)
			}
			return a.printServerInfo(s.Name, transportLabel(s), targetLabel(s), instr, tools)
		},
	}
}

func (a *app) printToolInfo(t *proto.Tool) error {
	p := a.Printer()
	if p.JSONMode() {
		return p.JSON(t)
	}
	p.Line(p.Bold(p.Cyan(t.Name)))
	if t.Title != "" {
		p.Line(p.Dim("  " + t.Title))
	}
	if t.Description != "" {
		p.Linef("\n%s", t.Description)
	}
	if len(t.InputSchema) > 0 {
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, t.InputSchema, "", "  "); err == nil {
			p.Linef("\n%s\n%s", p.Bold("Input schema:"), pretty.String())
		}
	}
	return nil
}

func (a *app) printServerInfo(name, transport, target, instructions string, tools []proto.Tool) error {
	p := a.Printer()
	if p.JSONMode() {
		return p.JSON(map[string]any{
			"name":         name,
			"transport":    transport,
			"target":       target,
			"instructions": instructions,
			"tools":        toolNames(tools),
		})
	}
	p.Linef("%s %s", p.Bold(p.Cyan(name)), p.Dim("("+transport+" → "+target+")"))
	if instructions != "" {
		p.Linef("\n%s\n%s", p.Bold("Instructions:"), instructions)
	}
	p.Linef("\n%s (%d)", p.Bold("Tools:"), len(tools))
	for _, t := range tools {
		if t.Description != "" {
			p.Linef("  %s — %s", t.Name, firstLine(t.Description))
		} else {
			p.Linef("  %s", t.Name)
		}
	}
	return nil
}
