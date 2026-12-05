package desktopmcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type fakeIPC struct{ calls []string }

func (f *fakeIPC) Call(target, function string, args ...string) (string, error) {
	f.calls = append(f.calls, strings.Join(append([]string{target, function}, args...), " "))
	return "", nil
}

func actionTool(t *testing.T, ipc *fakeIPC, name string) Tool {
	t.Helper()
	for _, tool := range ActionTools(Deps{}, ipc) {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("tool %s not registered", name)
	return Tool{}
}

func TestOpenPanelToolOpensSettingsSection(t *testing.T) {
	ipc := &fakeIPC{}
	tool := actionTool(t, ipc, "zenda_open_panel")
	if _, err := tool.Handler(context.Background(), json.RawMessage(`{"panel":"settings","arg":"Dictado"}`)); err != nil {
		t.Fatal(err)
	}
	if len(ipc.calls) != 1 || ipc.calls[0] != "settings openSection Dictado" {
		t.Fatalf("calls = %v", ipc.calls)
	}
}

func TestOpenPanelToolRejectsUnknownPanel(t *testing.T) {
	tool := actionTool(t, &fakeIPC{}, "zenda_open_panel")
	if _, err := tool.Handler(context.Background(), json.RawMessage(`{"panel":"nope"}`)); err == nil {
		t.Fatal("expected an error for an unknown panel")
	}
}

func TestActionToolsHaveRequiredAddress(t *testing.T) {
	for _, name := range []string{"desktop_focus_window", "desktop_move_window", "desktop_resize_window", "desktop_place_window"} {
		tool := actionTool(t, &fakeIPC{}, name)
		req, _ := tool.InputSchema["required"].([]string)
		if len(req) == 0 || req[0] != "address" {
			t.Fatalf("%s: required = %v", name, req)
		}
	}
}
