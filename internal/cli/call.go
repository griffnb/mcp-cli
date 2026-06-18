package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/griffnb/mcp-cli/internal/output"
	"github.com/spf13/cobra"
)

func newCallCommand(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "call <server> <tool> [json-args]",
		Short: "Call a tool. JSON args may be passed as an argument or on stdin.",
		Long: "Call a tool. Accepts `server tool` or `server/tool`. JSON args may " +
			"be the trailing argument or piped on stdin.",
		Args: cobra.RangeArgs(1, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			server, tool, inlineArgs, err := parseCallArgs(args)
			if err != nil {
				return output.Coded(output.CodeClient, err)
			}
			rawArgs, err := resolveArgs(inlineArgs)
			if err != nil {
				return output.Coded(output.CodeClient, err)
			}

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

			res, err := a.Backend().CallTool(ctx, s, tool, rawArgs)
			if err != nil {
				return output.Coded(output.CodeClient, err)
			}

			p := a.Printer()
			if p.JSONMode() {
				p.Raw(string(res.Raw))
				p.Line("")
			} else {
				p.Raw(res.Text)
				p.Line("")
			}
			if res.IsError {
				return output.Coded(output.CodeServer, errToolFailed(tool))
			}
			return nil
		},
	}
}

// parseCallArgs resolves server, tool, and optional inline JSON from the
// positional args, accepting both "server tool" and "server/tool" forms:
//
//	call srv tool '{...}'   -> srv, tool, {...}
//	call srv tool           -> srv, tool, (stdin)
//	call srv/tool '{...}'    -> srv, tool, {...}
//	call srv/tool            -> srv, tool, (stdin)
func parseCallArgs(args []string) (server, tool, inline string, err error) {
	hasSlash := strings.IndexByte(args[0], '/') >= 0
	switch len(args) {
	case 1:
		if !hasSlash {
			return "", "", "", fmt.Errorf("call requires a tool: use `call <server> <tool>` or `call <server/tool>`")
		}
		server, tool = splitSlash(args[0])
	case 2:
		if hasSlash {
			server, tool = splitSlash(args[0])
			inline = args[1]
		} else {
			server, tool = args[0], args[1]
		}
	default: // 3
		server, tool, inline = args[0], args[1], args[2]
		if hasSlash {
			server, tool = splitSlash(args[0])
			inline = args[2]
		}
	}
	if tool == "" {
		return "", "", "", fmt.Errorf("call requires a non-empty tool name")
	}
	return server, tool, inline, nil
}

func splitSlash(s string) (string, string) {
	i := strings.IndexByte(s, '/')
	return s[:i], s[i+1:]
}

// resolveArgs returns the inline JSON if non-empty, else reads stdin when it is
// piped (not a TTY), else empty.
func resolveArgs(inline string) (string, error) {
	if strings.TrimSpace(inline) != "" {
		return inline, nil
	}
	fi, err := os.Stdin.Stat()
	if err != nil {
		return "", nil
	}
	if fi.Mode()&os.ModeCharDevice == 0 { // piped
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	return "", nil
}
