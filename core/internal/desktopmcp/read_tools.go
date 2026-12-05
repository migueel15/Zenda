package desktopmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/migueel15/Zenda/core/internal/clipboard"
	"github.com/migueel15/Zenda/core/internal/config"
	"github.com/migueel15/Zenda/core/internal/hyprland/hyprctl"
	"github.com/migueel15/Zenda/core/internal/paths"
	"github.com/migueel15/Zenda/core/internal/secrets"
)

// longSideLimit keeps a default capture small enough for an agent to read
// without sending a full 4K frame.
const longSideLimit = 1568

// maxHistoryLimit caps how many clipboard entries a single call returns.
const maxHistoryLimit = 100

// Deps points the read tools at the desktop. Its zero value uses the running
// Hyprland session, grim, wl-paste and Zenda's own files; tests replace only
// the parts they need.
type Deps struct {
	Hyprctl     hyprctl.Runner
	Run         hyprctl.Runner
	ConfigFile  string
	HistoryFile string
}

func (d Deps) client() hyprctl.Client { return hyprctl.New(d.Hyprctl) }

func (d Deps) run() hyprctl.Runner {
	if d.Run != nil {
		return d.Run
	}
	return runCommand
}

func (d Deps) configFile() string {
	if d.ConfigFile != "" {
		return d.ConfigFile
	}
	return paths.ConfigFile()
}

func (d Deps) historyFile() string {
	if d.HistoryFile != "" {
		return d.HistoryFile
	}
	return filepath.Join(paths.StateDir(), "clipboard-history.json")
}

func runCommand(ctx context.Context, stdin io.Reader, name string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, name, args...)
	command.Stdin = stdin
	out, err := command.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return out, fmt.Errorf("%s: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return out, err
	}
	return out, nil
}

type point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type dimensions struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type monitorView struct {
	Name            string            `json:"name"`
	Description     string            `json:"description"`
	Width           int               `json:"width"`
	Height          int               `json:"height"`
	Position        point             `json:"position"`
	Scale           float64           `json:"scale"`
	Focused         bool              `json:"focused"`
	ActiveWorkspace hyprctl.Workspace `json:"activeWorkspace"`
}

type windowView struct {
	Address   string            `json:"address"`
	Class     string            `json:"class"`
	Title     string            `json:"title"`
	Workspace hyprctl.Workspace `json:"workspace"`
	Monitor   string            `json:"monitor"`
	Position  point             `json:"position"`
	Size      dimensions        `json:"size"`
	Floating  bool              `json:"floating"`
	Focused   bool              `json:"focused"`
}

// ReadTools returns the tools that inspect the desktop. They never change it:
// the agent decides when to call them.
func ReadTools(deps Deps) []Tool {
	return []Tool{
		{
			Name:        "desktop_monitors",
			Description: "List the connected monitors with name, description, resolution, position, scale, focused state and active workspace. Call it before capturing a screenshot when the user names a screen, a display or a position.",
			InputSchema: emptySchema(),
			Handler: func(ctx context.Context, _ json.RawMessage) (Result, error) {
				monitors, err := deps.client().Monitors(ctx)
				if err != nil {
					return Result{}, err
				}
				views := make([]monitorView, 0, len(monitors))
				for _, monitor := range monitors {
					if monitor.Disabled {
						continue
					}
					views = append(views, monitorView{
						Name:            monitor.Name,
						Description:     monitor.Description,
						Width:           monitor.Width,
						Height:          monitor.Height,
						Position:        point{X: monitor.X, Y: monitor.Y},
						Scale:           monitor.Scale,
						Focused:         monitor.Focused,
						ActiveWorkspace: monitor.ActiveWorkspace,
					})
				}
				return jsonResult(map[string]any{"monitors": views})
			},
		},
		{
			Name:        "desktop_windows",
			Description: "List the open windows with address, class, title, workspace, monitor, position, size, floating state and focus. Use it before acting on a window or when the user asks what is open; the optional monitor filter takes a name or index from desktop_monitors.",
			InputSchema: objectSchema(map[string]any{
				"monitor": map[string]any{
					"type":        "string",
					"description": "Optional monitor name or index, as returned by desktop_monitors.",
				},
			}),
			Handler: func(ctx context.Context, raw json.RawMessage) (Result, error) {
				var args struct {
					Monitor string `json:"monitor"`
				}
				if err := decodeArguments(raw, &args); err != nil {
					return Result{}, err
				}
				client := deps.client()
				monitors, err := client.Monitors(ctx)
				if err != nil {
					return Result{}, err
				}
				index, err := monitorIndex(monitors, args.Monitor)
				if err != nil {
					return Result{}, err
				}
				windows, err := client.Windows(ctx)
				if err != nil {
					return Result{}, err
				}
				views := make([]windowView, 0, len(windows))
				for _, window := range windows {
					if index >= 0 && window.Monitor != index {
						continue
					}
					views = append(views, viewWindow(window, monitors))
				}
				return jsonResult(map[string]any{"windows": views})
			},
		},
		{
			Name:        "desktop_active_window",
			Description: "Return the focused window with address, class, title, workspace, monitor, position and size. Use it when the user refers to the window they are using.",
			InputSchema: emptySchema(),
			Handler: func(ctx context.Context, _ json.RawMessage) (Result, error) {
				client := deps.client()
				window, err := client.ActiveWindow(ctx)
				if err != nil {
					return Result{}, err
				}
				if window.Address == "" {
					return Text("No active window."), nil
				}
				monitors, err := client.Monitors(ctx)
				if err != nil {
					return Result{}, err
				}
				return jsonResult(viewWindow(window, monitors))
			},
		},
		{
			Name:        "desktop_screenshot",
			Description: "Capture a PNG screenshot of a monitor, a window or a rectangular region in global layout coordinates. Choose only one of monitor, window or region; monitor defaults to the focused one. Returns the image and its geometry, with the long side reduced to 1568 px unless full_resolution is true.",
			InputSchema: objectSchema(map[string]any{
				"monitor": map[string]any{
					"type":        "string",
					"description": "Monitor name from desktop_monitors. Defaults to the focused monitor.",
				},
				"window": map[string]any{
					"type":        "string",
					"description": "Window address from desktop_windows.",
				},
				"region": map[string]any{
					"type":        "object",
					"description": "Rectangular crop in global layout coordinates.",
					"properties": map[string]any{
						"x":      map[string]any{"type": "integer"},
						"y":      map[string]any{"type": "integer"},
						"width":  map[string]any{"type": "integer"},
						"height": map[string]any{"type": "integer"},
					},
					"required": []string{"x", "y", "width", "height"},
				},
				"full_resolution": map[string]any{
					"type":        "boolean",
					"description": "Keep the capture at the monitor resolution instead of shrinking it.",
				},
			}),
			Handler: func(ctx context.Context, raw json.RawMessage) (Result, error) {
				var args screenshotArgs
				if err := decodeArguments(raw, &args); err != nil {
					return Result{}, err
				}
				image, text, err := capture(ctx, deps, args)
				if err != nil {
					return Result{}, err
				}
				return Image(image, "image/png", text), nil
			},
		},
		{
			Name:        "desktop_clipboard",
			Description: "Read the current clipboard text and, when history_limit is set, the most recent clipboard entries. Use it when the user refers to something they just copied.",
			InputSchema: objectSchema(map[string]any{
				"history_limit": map[string]any{
					"type":        "integer",
					"description": fmt.Sprintf("How many recent entries to include, from 0 to %d. Zero returns only the current text.", maxHistoryLimit),
					"minimum":     0,
					"maximum":     maxHistoryLimit,
				},
			}),
			Handler: func(ctx context.Context, raw json.RawMessage) (Result, error) {
				var args struct {
					HistoryLimit int `json:"history_limit"`
				}
				if err := decodeArguments(raw, &args); err != nil {
					return Result{}, err
				}
				if args.HistoryLimit < 0 || args.HistoryLimit > maxHistoryLimit {
					return Result{}, fmt.Errorf("history_limit must be between 0 and %d", maxHistoryLimit)
				}
				view := clipboardView{}
				if out, err := deps.run()(ctx, nil, "wl-paste", "--type", "text", "--no-newline"); err == nil {
					view.Text = string(out)
				} else {
					view.Unavailable = err.Error()
				}
				if args.HistoryLimit > 0 {
					entries, err := (clipboard.Store{Path: deps.historyFile()}).List()
					if err != nil {
						return Result{}, err
					}
					if len(entries) > args.HistoryLimit {
						entries = entries[:args.HistoryLimit]
					}
					view.History = entries
				}
				return jsonResult(view)
			},
		},
		{
			Name:        "zenda_settings",
			Description: "Return Zenda's user settings from the config file, excluding secrets. Use it to answer questions about the user's desktop configuration.",
			InputSchema: emptySchema(),
			Handler: func(_ context.Context, _ json.RawMessage) (Result, error) {
				values, err := config.Load(deps.configFile())
				if err != nil {
					return Result{}, err
				}
				visible := make(map[string]string, len(values))
				for name, value := range values {
					if !secrets.IsSecret(name) {
						visible[name] = value
					}
				}
				return jsonResult(visible)
			},
		},
	}
}

type screenshotArgs struct {
	Monitor        string            `json:"monitor"`
	Window         string            `json:"window"`
	Region         *screenshotRegion `json:"region"`
	FullResolution bool              `json:"full_resolution"`
}

type screenshotRegion struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type clipboardView struct {
	Text        string            `json:"text"`
	Unavailable string            `json:"unavailable,omitempty"`
	History     []clipboard.Entry `json:"history,omitempty"`
}

// capture builds the grim invocation for the requested area and returns the
// PNG with a text description of the result.
func capture(ctx context.Context, deps Deps, args screenshotArgs) ([]byte, string, error) {
	selected := 0
	if args.Monitor != "" {
		selected++
	}
	if args.Window != "" {
		selected++
	}
	if args.Region != nil {
		selected++
	}
	if selected > 1 {
		return nil, "", errors.New("choose only one of monitor, window or region")
	}

	client := deps.client()
	monitors, err := client.Monitors(ctx)
	if err != nil {
		return nil, "", err
	}

	var grim []string
	var description string
	var longSide int
	var scale float64
	switch {
	case args.Region != nil:
		region := *args.Region
		if region.Width <= 0 || region.Height <= 0 {
			return nil, "", errors.New("region width and height must be positive")
		}
		scale = regionScale(monitors, region)
		longSide = max(region.Width, region.Height)
		grim = []string{"-g", fmt.Sprintf("%d,%d,%dx%d", region.X, region.Y, region.Width, region.Height)}
		description = fmt.Sprintf("region %d,%d %dx%d", region.X, region.Y, region.Width, region.Height)
	case args.Window != "":
		windows, err := client.Windows(ctx)
		if err != nil {
			return nil, "", err
		}
		window, err := findWindow(windows, args.Window)
		if err != nil {
			return nil, "", err
		}
		width, height := window.Size[0], window.Size[1]
		if width <= 0 || height <= 0 {
			return nil, "", fmt.Errorf("window %s has no usable size", window.Address)
		}
		scale = 1
		if window.Monitor >= 0 && window.Monitor < len(monitors) && monitors[window.Monitor].Scale > 0 {
			scale = monitors[window.Monitor].Scale
		}
		longSide = max(width, height)
		grim = []string{"-g", fmt.Sprintf("%d,%d,%dx%d", window.At[0], window.At[1], width, height)}
		description = fmt.Sprintf("window %s", window.Address)
	default:
		monitor, err := selectMonitor(monitors, args.Monitor)
		if err != nil {
			return nil, "", err
		}
		scale = monitor.Scale
		if scale <= 0 {
			scale = 1
		}
		longSide = max(int(math.Round(float64(monitor.Width)/scale)), int(math.Round(float64(monitor.Height)/scale)))
		grim = []string{"-o", monitor.Name}
		description = fmt.Sprintf("monitor %s at %d,%d", monitor.Name, monitor.X, monitor.Y)
	}

	// grim scales layout coordinates, and its default is the highest output
	// scale. Passing the factor explicitly keeps the capture at the monitor's
	// native resolution or caps it at the limit, whichever is smaller.
	factor := scale
	if !args.FullResolution {
		factor = math.Min(scale, float64(longSideLimit)/float64(longSide))
	}
	factor = math.Floor(factor*10000) / 10000
	grim = append(grim, "-s", strconv.FormatFloat(factor, 'f', -1, 64))
	grim = append(grim, "-t", "png", "-")

	image, err := deps.run()(ctx, nil, "grim", grim...)
	if err != nil {
		return nil, "", fmt.Errorf("capture screenshot: %w", err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(image))
	if err != nil {
		return nil, "", fmt.Errorf("capture screenshot: %w", err)
	}
	text := fmt.Sprintf("Captured %s. The image is %dx%d px (image/png).", description, config.Width, config.Height)
	return image, text, nil
}

func selectMonitor(monitors []hyprctl.Monitor, name string) (hyprctl.Monitor, error) {
	for _, monitor := range monitors {
		if monitor.Disabled {
			continue
		}
		if name == "" && monitor.Focused {
			return monitor, nil
		}
		if name != "" && monitor.Name == name {
			return monitor, nil
		}
	}
	if name != "" {
		return hyprctl.Monitor{}, fmt.Errorf("no enabled monitor named %q", name)
	}
	for _, monitor := range monitors {
		if !monitor.Disabled {
			return monitor, nil
		}
	}
	return hyprctl.Monitor{}, errors.New("no enabled monitor")
}

func findWindow(windows []hyprctl.Window, address string) (hyprctl.Window, error) {
	for _, window := range windows {
		if strings.EqualFold(window.Address, address) {
			return window, nil
		}
	}
	return hyprctl.Window{}, fmt.Errorf("no window with address %q", address)
}

// regionScale uses the monitor with the largest overlap, because grim scales
// the cropped image by the scale of the output it comes from.
func regionScale(monitors []hyprctl.Monitor, region screenshotRegion) float64 {
	bestArea := 0
	scale := 1.0
	for _, monitor := range monitors {
		if monitor.Disabled || monitor.Scale <= 0 {
			continue
		}
		logical := screenshotRegion{
			X:      monitor.X,
			Y:      monitor.Y,
			Width:  int(math.Round(float64(monitor.Width) / monitor.Scale)),
			Height: int(math.Round(float64(monitor.Height) / monitor.Scale)),
		}
		if area := overlap(region, logical); area > bestArea {
			bestArea = area
			scale = monitor.Scale
		}
	}
	return scale
}

func overlap(a, b screenshotRegion) int {
	left := max(a.X, b.X)
	top := max(a.Y, b.Y)
	right := min(a.X+a.Width, b.X+b.Width)
	bottom := min(a.Y+a.Height, b.Y+b.Height)
	if right <= left || bottom <= top {
		return 0
	}
	return (right - left) * (bottom - top)
}

func monitorIndex(monitors []hyprctl.Monitor, filter string) (int, error) {
	if filter == "" {
		return -1, nil
	}
	for i, monitor := range monitors {
		if monitor.Name == filter {
			return i, nil
		}
	}
	index, err := strconv.Atoi(filter)
	if err != nil || index < 0 || index >= len(monitors) {
		return -1, fmt.Errorf("no monitor named %q", filter)
	}
	return index, nil
}

func viewWindow(window hyprctl.Window, monitors []hyprctl.Monitor) windowView {
	name := ""
	if window.Monitor >= 0 && window.Monitor < len(monitors) {
		name = monitors[window.Monitor].Name
	}
	return windowView{
		Address:   window.Address,
		Class:     window.Class,
		Title:     window.Title,
		Workspace: window.Workspace,
		Monitor:   name,
		Position:  point{X: window.At[0], Y: window.At[1]},
		Size:      dimensions{Width: window.Size[0], Height: window.Size[1]},
		Floating:  window.Floating,
		Focused:   window.FocusHistoryID == 0,
	}
}

func jsonResult(value any) (Result, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return Result{}, err
	}
	return Text(string(data)), nil
}

func decodeArguments(raw json.RawMessage, into any) error {
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage("{}")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(into)
}

func emptySchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
}

func objectSchema(properties map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
}
