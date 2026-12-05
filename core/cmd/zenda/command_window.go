package main

import (
	"errors"
	"fmt"
	"strconv"
	"text/tabwriter"

	"github.com/migueel15/Zenda/core/internal/desktop"
	"github.com/migueel15/Zenda/core/internal/hyprland/hyprctl"
	"github.com/migueel15/Zenda/core/internal/windowfocus"
	"github.com/spf13/cobra"
)

func windowCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "window",
		Short: "Manage desktop windows",
	}
	cmd.AddCommand(windowListCmd())
	cmd.AddCommand(windowFocusCmd())
	cmd.AddCommand(windowFocusAddressCmd())
	cmd.AddCommand(windowMoveCmd())
	cmd.AddCommand(windowResizeCmd())
	cmd.AddCommand(windowPlaceCmd())
	return cmd
}

// windowClient returns a Hyprland client, or explains why no action is
// possible outside a Hyprland session.
func windowClient(cmd *cobra.Command) (hyprctl.Client, error) {
	if !hyprctl.InSession() {
		cmd.SilenceUsage = true
		return hyprctl.Client{}, errors.New("no hay una sesión de Hyprland activa")
	}
	return hyprctl.New(nil), nil
}

func windowListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List mapped windows with their addresses",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := windowClient(cmd)
			if err != nil {
				return err
			}
			windows, err := client.Windows(cmd.Context())
			if err != nil {
				return err
			}
			asJSON, _ := cmd.Flags().GetBool("json")
			if asJSON {
				return writeJSON(cmd, windows)
			}
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(table, "ADDRESS\tCLASS\tTITLE\tFLOATING")
			for _, window := range windows {
				fmt.Fprintf(table, "%s\t%s\t%s\t%t\n", window.Address, window.Class, window.Title, window.Floating)
			}
			return table.Flush()
		},
	}
	cmd.Flags().Bool("json", false, "Mostrar como JSON")
	return cmd
}

func windowFocusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "focus <class>",
		Short: "Focus the first window with an exact class match",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			backend, err := windowfocus.DetectBackend()
			if err != nil {
				cmd.SilenceUsage = true
				return err
			}
			if err := windowfocus.FocusClass(cmd.Context(), backend, args[0]); err != nil {
				cmd.SilenceUsage = true
				return err
			}
			return nil
		},
	}
}

func windowFocusAddressCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "focus-address <address>",
		Short: "Focus the window with the given address",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := windowClient(cmd)
			if err != nil {
				return err
			}
			cmd.SilenceUsage = true
			return desktop.FocusWindow(cmd.Context(), client, args[0])
		},
	}
}

func windowMoveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "move <address> (--monitor <name> | --workspace <name>)",
		Short: "Move a window to a monitor or workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := windowClient(cmd)
			if err != nil {
				return err
			}
			monitor, _ := cmd.Flags().GetString("monitor")
			workspace, _ := cmd.Flags().GetString("workspace")
			cmd.SilenceUsage = true
			return desktop.MoveWindow(cmd.Context(), client, args[0], monitor, workspace)
		},
	}
	cmd.Flags().String("monitor", "", "Mover al monitor indicado")
	cmd.Flags().String("workspace", "", "Mover al espacio de trabajo indicado")
	return cmd
}

func windowResizeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "resize <address> <width> <height>",
		Short: "Resize a window, floating it first when it is tiled",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := windowClient(cmd)
			if err != nil {
				return err
			}
			width, err := strconv.Atoi(args[1])
			if err != nil {
				cmd.SilenceUsage = true
				return fmt.Errorf("ancho inválido %q", args[1])
			}
			height, err := strconv.Atoi(args[2])
			if err != nil {
				cmd.SilenceUsage = true
				return fmt.Errorf("alto inválido %q", args[2])
			}
			cmd.SilenceUsage = true
			return desktop.ResizeWindow(cmd.Context(), client, args[0], width, height)
		},
	}
}

func windowPlaceCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "place <address> <x> <y>",
		Short: "Place a floating window at a position on its monitor",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := windowClient(cmd)
			if err != nil {
				return err
			}
			x, err := strconv.Atoi(args[1])
			if err != nil {
				cmd.SilenceUsage = true
				return fmt.Errorf("coordenada x inválida %q", args[1])
			}
			y, err := strconv.Atoi(args[2])
			if err != nil {
				cmd.SilenceUsage = true
				return fmt.Errorf("coordenada y inválida %q", args[2])
			}
			cmd.SilenceUsage = true
			return desktop.PlaceWindow(cmd.Context(), client, args[0], x, y)
		},
	}
}
