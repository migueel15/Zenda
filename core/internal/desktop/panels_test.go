package desktop

import (
	"slices"
	"strings"
	"testing"
)

type call struct {
	target   string
	function string
	args     []string
}

type fakeIPC struct{ calls []call }

func (f *fakeIPC) Call(target, function string, args ...string) (string, error) {
	f.calls = append(f.calls, call{target: target, function: function, args: args})
	return "", nil
}

func TestPanelsAreSorted(t *testing.T) {
	want := []string{"launcher", "quick-prompt", "settings", "theme-picker", "wallpaper-picker"}
	if got := Panels(); !slices.Equal(got, want) {
		t.Fatalf("panels = %q", got)
	}
}

func TestOpenPanelCallsExistingHandlers(t *testing.T) {
	tests := []struct {
		panel, arg string
		want       call
	}{
		{"launcher", "", call{target: "launcher", function: "toggle"}},
		{"launcher", "DP-2", call{target: "launcher", function: "toggleOnScreen", args: []string{"DP-2"}}},
		{"settings", "", call{target: "settings", function: "open"}},
		{"settings", "Dictado", call{target: "settings", function: "openSection", args: []string{"Dictado"}}},
		{"quick-prompt", "", call{target: "quickprompt", function: "toggle"}},
		{"quick-prompt", "hola", call{target: "quickprompt", function: "open", args: []string{"hola"}}},
		{"theme-picker", "", call{target: "theme", function: "openPicker"}},
		{"wallpaper-picker", "", call{target: "wallpaper", function: "openPicker"}},
	}
	for _, test := range tests {
		ipc := &fakeIPC{}
		if err := OpenPanel(ipc, test.panel, test.arg); err != nil {
			t.Fatalf("%s: %v", test.panel, err)
		}
		if len(ipc.calls) != 1 {
			t.Fatalf("%s: calls = %+v", test.panel, ipc.calls)
		}
		got := ipc.calls[0]
		if got.target != test.want.target || got.function != test.want.function || !slices.Equal(got.args, test.want.args) {
			t.Fatalf("%s: call = %+v", test.panel, got)
		}
	}
}

func TestOpenPanelRejectsUnknownNameAndUnexpectedArg(t *testing.T) {
	ipc := &fakeIPC{}
	err := OpenPanel(ipc, "browser", "")
	if err == nil || !strings.Contains(err.Error(), "launcher, quick-prompt, settings, theme-picker, wallpaper-picker") {
		t.Fatalf("unknown panel = %v", err)
	}
	if err := OpenPanel(ipc, "theme-picker", "x"); err == nil {
		t.Fatal("theme-picker accepted an argument")
	}
	if len(ipc.calls) != 0 {
		t.Fatalf("calls = %+v", ipc.calls)
	}
}
