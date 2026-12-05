package main

import (
	"fmt"

	"github.com/migueel15/Zenda/core/internal/desktop"
	"github.com/spf13/cobra"
)

func panelCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "panel",
		Short: "Open Zenda shell panels",
	}
	cmd.AddCommand(panelOpenCmd())
	cmd.AddCommand(panelListCmd())
	return cmd
}

// shellIPC adapts the CLI IPC helper to the desktop package interface.
type shellIPC struct{ cmd *cobra.Command }

func (s shellIPC) Call(target, function string, args ...string) (string, error) {
	return callShellIPC(s.cmd, target, function, args...)
}

func panelOpenCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "open <panel> [arg]",
		Short: "Open a Zenda panel",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			arg := ""
			if len(args) == 2 {
				arg = args[1]
			}
			return desktop.OpenPanel(shellIPC{cmd}, args[0], arg)
		},
	}
}

func panelListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the panels that can be opened",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			for _, name := range desktop.Panels() {
				fmt.Fprintln(cmd.OutOrStdout(), name)
			}
			return nil
		},
	}
}
