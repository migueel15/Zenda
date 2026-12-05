package desktopmcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/migueel15/Zenda/core/internal/desktop"
)

// ActionTools exposes the desktop actions. They change the user's screen, so
// their descriptions ask the agent to act only on an explicit request.
func ActionTools(deps Deps, ipc desktop.IPC) []Tool {
	address := map[string]any{
		"type":        "string",
		"description": "Window address as returned by desktop_windows or desktop_active_window.",
	}
	done := func(format string, args ...any) (Result, error) {
		return Text(fmt.Sprintf(format, args...)), nil
	}
	return []Tool{
		{
			Name:        "desktop_focus_window",
			Description: "Give the keyboard focus to a window. Use it only when the user asks to switch to or bring up a window; find its address with desktop_windows first.",
			InputSchema: required(objectSchema(map[string]any{"address": address}), "address"),
			Handler: func(ctx context.Context, raw json.RawMessage) (Result, error) {
				var args struct {
					Address string `json:"address"`
				}
				if err := decodeArguments(raw, &args); err != nil {
					return Result{}, err
				}
				if err := desktop.FocusWindow(ctx, deps.client(), args.Address); err != nil {
					return Result{}, err
				}
				return done("Focused window %s.", args.Address)
			},
		},
		{
			Name:        "desktop_move_window",
			Description: "Move a window to another monitor or workspace. Set exactly one of monitor (name from desktop_monitors) or workspace (id or name). Use it only when the user asks to move a window.",
			InputSchema: required(objectSchema(map[string]any{
				"address":   address,
				"monitor":   map[string]any{"type": "string", "description": "Target monitor name, e.g. DP-3."},
				"workspace": map[string]any{"type": "string", "description": "Target workspace id or name."},
			}), "address"),
			Handler: func(ctx context.Context, raw json.RawMessage) (Result, error) {
				var args struct {
					Address   string `json:"address"`
					Monitor   string `json:"monitor"`
					Workspace string `json:"workspace"`
				}
				if err := decodeArguments(raw, &args); err != nil {
					return Result{}, err
				}
				if err := desktop.MoveWindow(ctx, deps.client(), args.Address, args.Monitor, args.Workspace); err != nil {
					return Result{}, err
				}
				return done("Moved window %s to %s.", args.Address, strings.TrimSpace(args.Monitor+args.Workspace))
			},
		},
		{
			Name:        "desktop_resize_window",
			Description: "Give a window an absolute size in pixels. A tiled window becomes floating first. Use it only when the user asks to resize a window.",
			InputSchema: required(objectSchema(map[string]any{
				"address": address,
				"width":   map[string]any{"type": "integer", "minimum": 1},
				"height":  map[string]any{"type": "integer", "minimum": 1},
			}), "address", "width", "height"),
			Handler: func(ctx context.Context, raw json.RawMessage) (Result, error) {
				var args struct {
					Address       string `json:"address"`
					Width, Height int
				}
				if err := decodeArguments(raw, &args); err != nil {
					return Result{}, err
				}
				if err := desktop.ResizeWindow(ctx, deps.client(), args.Address, args.Width, args.Height); err != nil {
					return Result{}, err
				}
				return done("Resized window %s to %dx%d.", args.Address, args.Width, args.Height)
			},
		},
		{
			Name:        "desktop_place_window",
			Description: "Move a window to a position local to its monitor, in pixels from the top-left corner. A tiled window becomes floating first. Use it only when the user asks to place a window.",
			InputSchema: required(objectSchema(map[string]any{
				"address": address,
				"x":       map[string]any{"type": "integer"},
				"y":       map[string]any{"type": "integer"},
			}), "address", "x", "y"),
			Handler: func(ctx context.Context, raw json.RawMessage) (Result, error) {
				var args struct {
					Address string `json:"address"`
					X, Y    int
				}
				if err := decodeArguments(raw, &args); err != nil {
					return Result{}, err
				}
				if err := desktop.PlaceWindow(ctx, deps.client(), args.Address, args.X, args.Y); err != nil {
					return Result{}, err
				}
				return done("Placed window %s at %d,%d.", args.Address, args.X, args.Y)
			},
		},
		{
			Name: "zenda_open_panel",
			Description: "Open a Zenda panel. panel is one of: " + strings.Join(desktop.Panels(), ", ") +
				". arg is optional: a settings section label (e.g. \"Dictado\") for settings, a screen name for launcher. Use it when the user asks to open one of them.",
			InputSchema: required(objectSchema(map[string]any{
				"panel": map[string]any{"type": "string", "enum": desktop.Panels()},
				"arg":   map[string]any{"type": "string"},
			}), "panel"),
			Handler: func(_ context.Context, raw json.RawMessage) (Result, error) {
				var args struct {
					Panel string `json:"panel"`
					Arg   string `json:"arg"`
				}
				if err := decodeArguments(raw, &args); err != nil {
					return Result{}, err
				}
				if err := desktop.OpenPanel(ipc, args.Panel, args.Arg); err != nil {
					return Result{}, err
				}
				return done("Opened %s.", args.Panel)
			},
		},
	}
}

func required(schema map[string]any, names ...string) map[string]any {
	schema["required"] = names
	return schema
}
