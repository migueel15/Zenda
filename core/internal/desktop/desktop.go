// Package desktop groups the window and panel actions that Zenda exposes over
// its CLI and, later, over MCP. Every action is a plain function over an
// injected hyprctl client or shell IPC caller, so callers build no dispatchers
// and tests use a fake runner.
//
// The package never closes windows or starts applications.
package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/migueel15/Zenda/core/internal/hyprland/hyprctl"
)

// FocusWindow gives the keyboard to the window with the given address.
func FocusWindow(ctx context.Context, client hyprctl.Client, address string) error {
	normalized, err := normalizeAddress(address)
	if err != nil {
		return err
	}
	return client.FocusWindow(ctx, normalized)
}

// MoveWindow sends a window to a monitor or to a workspace. Exactly one of
// monitor and workspace must be set. Moving to a monitor follows the window,
// while moving to a workspace keeps the focus where it is.
func MoveWindow(ctx context.Context, client hyprctl.Client, address, monitor, workspace string) error {
	normalized, err := normalizeAddress(address)
	if err != nil {
		return err
	}
	monitor = strings.TrimSpace(monitor)
	workspace = strings.TrimSpace(workspace)
	switch {
	case monitor == "" && workspace == "":
		return fmt.Errorf("indica un monitor o un espacio de trabajo")
	case monitor != "" && workspace != "":
		return fmt.Errorf("elige un monitor o un espacio de trabajo, no ambos")
	case monitor != "":
		return client.Dispatch(ctx, hyprctl.DspMoveWindowToMonitor(normalized, monitor))
	default:
		return client.Dispatch(ctx, hyprctl.DspMoveWindowToWorkspace(normalized, workspace))
	}
}

// ResizeWindow gives a window an absolute size. A tiled window is made
// floating first, because a tiling layout owns the size of its columns.
func ResizeWindow(ctx context.Context, client hyprctl.Client, address string, width, height int) error {
	normalized, err := normalizeAddress(address)
	if err != nil {
		return err
	}
	if width <= 0 || height <= 0 {
		return fmt.Errorf("el ancho y el alto deben ser mayores que cero")
	}
	if err := ensureFloating(ctx, client, normalized); err != nil {
		return err
	}
	return client.Dispatch(ctx, hyprctl.DspResizeWindow(normalized, width, height))
}

// PlaceWindow moves a floating window to the given position, local to its
// monitor. A tiled window is made floating first.
func PlaceWindow(ctx context.Context, client hyprctl.Client, address string, x, y int) error {
	normalized, err := normalizeAddress(address)
	if err != nil {
		return err
	}
	if err := ensureFloating(ctx, client, normalized); err != nil {
		return err
	}
	return client.Dispatch(ctx, hyprctl.DspMoveWindowTo(normalized, x, y))
}

// ensureFloating makes the window floating unless it already is, and fails when
// the address does not name a mapped window.
func ensureFloating(ctx context.Context, client hyprctl.Client, address string) error {
	windows, err := client.Windows(ctx)
	if err != nil {
		return err
	}
	for _, window := range windows {
		if !strings.EqualFold(window.Address, address) {
			continue
		}
		if window.Floating {
			return nil
		}
		return client.Dispatch(ctx, hyprctl.DspSetWindowFloating(address))
	}
	return fmt.Errorf("no se encontró la ventana %s; consulta las direcciones con `zenda window list`", address)
}

// normalizeAddress accepts an address with or without the "address:" prefix
// and returns the canonical hexadecimal form Hyprland reports.
func normalizeAddress(address string) (string, error) {
	address = strings.TrimSpace(strings.ToLower(address))
	address = strings.TrimPrefix(address, "address:")
	value, err := strconv.ParseUint(address, 0, 64)
	if err != nil {
		return "", fmt.Errorf("dirección de ventana inválida %q", address)
	}
	return fmt.Sprintf("0x%x", value), nil
}
