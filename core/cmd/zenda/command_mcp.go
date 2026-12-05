package main

import (
	"github.com/migueel15/Zenda/core/internal/desktopmcp"
	"github.com/spf13/cobra"
)

// mcpCmd serves the desktop to MCP clients. Everything it writes to stdout is
// JSON-RPC, so logging or prompts must go to stderr.
func mcpCmd() *cobra.Command {
	return &cobra.Command{
		Use:          "mcp",
		Short:        "Exponer el escritorio a clientes MCP por stdio",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			deps := desktopmcp.Deps{}
			tools := append(desktopmcp.ReadTools(deps), desktopmcp.ActionTools(deps, shellIPC{cmd})...)
			server := desktopmcp.NewServer(tools...)
			return server.Serve(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
}
