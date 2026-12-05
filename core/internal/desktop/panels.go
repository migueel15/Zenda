package desktop

import (
	"fmt"
	"sort"
	"strings"
)

// IPC calls a function on a target of the running Zenda shell.
type IPC interface {
	Call(target, function string, args ...string) (string, error)
}

// panel describes how a named panel is opened over the shell IPC.
type panel struct {
	target   string
	function string
	// withArg names the function to call instead when an argument is given.
	// Empty means the panel takes no argument.
	withArg string
}

// panels is the closed set of panels the CLI and MCP can open. Each entry uses
// an IpcHandler that already exists in the running shell.
var panels = map[string]panel{
	"launcher":         {target: "launcher", function: "toggle", withArg: "toggleOnScreen"},
	"settings":         {target: "settings", function: "open", withArg: "openSection"},
	"quick-prompt":     {target: "quickprompt", function: "toggle", withArg: "open"},
	"theme-picker":     {target: "theme", function: "openPicker"},
	"wallpaper-picker": {target: "wallpaper", function: "openPicker"},
}

// Panels returns the names of the panels that can be opened, sorted.
func Panels() []string {
	names := make([]string, 0, len(panels))
	for name := range panels {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// OpenPanel opens a named panel through the shell IPC. The only argument in use
// is a launcher screen name, a settings section label or quick prompt text.
func OpenPanel(ipc IPC, name, arg string) error {
	name = strings.TrimSpace(name)
	entry, ok := panels[name]
	if !ok {
		return fmt.Errorf("panel desconocido %q; válidos: %s", name, strings.Join(Panels(), ", "))
	}
	arg = strings.TrimSpace(arg)
	if arg != "" {
		if entry.withArg == "" {
			return fmt.Errorf("el panel %q no acepta argumentos", name)
		}
		if _, err := ipc.Call(entry.target, entry.withArg, arg); err != nil {
			return err
		}
		return nil
	}
	_, err := ipc.Call(entry.target, entry.function)
	return err
}
