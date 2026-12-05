package main

import (
	"github.com/spf13/cobra"
)

const quickPromptTarget = "quickprompt"

func quickPromptCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "quickprompt",
		Short: "Control the quick prompt panel of the shell",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "toggle",
		Short: "Open or close the quick prompt panel",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := callShellIPC(cmd, quickPromptTarget, "toggle")
			return err
		},
	})
	return cmd
}
