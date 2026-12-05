package desktop

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/migueel15/Zenda/core/internal/hyprland/hyprctl"
)

// fakeHypr records the hyprctl invocations and answers queries with windows.
func fakeHypr(windows string, calls *[][]string) hyprctl.Runner {
	return func(_ context.Context, _ io.Reader, name string, args ...string) ([]byte, error) {
		*calls = append(*calls, append([]string{name}, args...))
		if len(args) > 0 && args[0] == "-j" {
			return []byte(windows), nil
		}
		return []byte("ok"), nil
	}
}

func dispatches(calls [][]string) []string {
	var out []string
	for _, call := range calls {
		if len(call) >= 3 && call[1] == "dispatch" {
			out = append(out, call[2])
		}
	}
	return out
}

func TestMoveWindowToMonitor(t *testing.T) {
	var calls [][]string
	client := hyprctl.New(fakeHypr("", &calls))
	if err := MoveWindow(context.Background(), client, "0x1a", "DP-2", ""); err != nil {
		t.Fatal(err)
	}
	want := []string{`hl.dsp.window.move({ monitor = "DP-2", window = "address:0x1a" })`}
	if got := dispatches(calls); !slices.Equal(got, want) {
		t.Fatalf("dispatchers = %q", got)
	}
}

func TestMoveWindowToWorkspaceDoesNotFollow(t *testing.T) {
	var calls [][]string
	client := hyprctl.New(fakeHypr("", &calls))
	if err := MoveWindow(context.Background(), client, "address:0X1A", "", "3"); err != nil {
		t.Fatal(err)
	}
	want := []string{`hl.dsp.window.move({ workspace = "3", follow = false, window = "address:0x1a" })`}
	if got := dispatches(calls); !slices.Equal(got, want) {
		t.Fatalf("dispatchers = %q", got)
	}
}

func TestMoveWindowRequiresExactlyOneTarget(t *testing.T) {
	var calls [][]string
	client := hyprctl.New(fakeHypr("", &calls))
	if err := MoveWindow(context.Background(), client, "0x1a", "", ""); err == nil {
		t.Fatal("missing target accepted")
	}
	if err := MoveWindow(context.Background(), client, "0x1a", "DP-1", "3"); err == nil {
		t.Fatal("two targets accepted")
	}
	if len(calls) != 0 {
		t.Fatalf("calls = %q", calls)
	}
}

func TestResizeWindowFloatsTiledWindowFirst(t *testing.T) {
	var calls [][]string
	windows := `[{"address":"0x1a","class":"kitty","floating":false}]`
	client := hyprctl.New(fakeHypr(windows, &calls))
	if err := ResizeWindow(context.Background(), client, "0x1a", 800, 600); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`hl.dsp.window.float({ action = "on", window = "address:0x1a" })`,
		`hl.dsp.window.resize({ x = 800, y = 600, window = "address:0x1a" })`,
	}
	if got := dispatches(calls); !slices.Equal(got, want) {
		t.Fatalf("dispatchers = %q", got)
	}
	if calls[0][1] != "-j" || calls[0][2] != "clients" {
		t.Fatalf("first call = %q", calls[0])
	}
}

func TestResizeWindowKeepsFloatingWindow(t *testing.T) {
	var calls [][]string
	windows := `[{"address":"0x1a","class":"kitty","floating":true}]`
	client := hyprctl.New(fakeHypr(windows, &calls))
	if err := ResizeWindow(context.Background(), client, "0x1a", 800, 600); err != nil {
		t.Fatal(err)
	}
	want := []string{`hl.dsp.window.resize({ x = 800, y = 600, window = "address:0x1a" })`}
	if got := dispatches(calls); !slices.Equal(got, want) {
		t.Fatalf("dispatchers = %q", got)
	}
}

func TestResizeWindowRejectsSizeAndUnknownAddress(t *testing.T) {
	var calls [][]string
	client := hyprctl.New(fakeHypr(`[{"address":"0x1a","floating":true}]`, &calls))
	if err := ResizeWindow(context.Background(), client, "0x1a", 0, 600); err == nil {
		t.Fatal("zero width accepted")
	}
	if err := ResizeWindow(context.Background(), client, "0x2b", 800, 600); err == nil || !strings.Contains(err.Error(), "no se encontró") {
		t.Fatalf("unknown window = %v", err)
	}
	if got := dispatches(calls); got != nil {
		t.Fatalf("dispatchers = %q", got)
	}
}

func TestPlaceWindowFloatsTiledWindowAndMovesIt(t *testing.T) {
	var calls [][]string
	windows := `[{"address":"0x1a","floating":false}]`
	client := hyprctl.New(fakeHypr(windows, &calls))
	if err := PlaceWindow(context.Background(), client, "0x1a", 40, -20); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`hl.dsp.window.float({ action = "on", window = "address:0x1a" })`,
		`hl.dsp.window.move({ x = 40, y = -20, window = "address:0x1a" })`,
	}
	if got := dispatches(calls); !slices.Equal(got, want) {
		t.Fatalf("dispatchers = %q", got)
	}
}

func TestFocusWindow(t *testing.T) {
	var calls [][]string
	client := hyprctl.New(fakeHypr("", &calls))
	if err := FocusWindow(context.Background(), client, "address:0x1A"); err != nil {
		t.Fatal(err)
	}
	want := []string{`hl.dsp.focus({ window = "address:0x1a" })`}
	if got := dispatches(calls); !slices.Equal(got, want) {
		t.Fatalf("dispatchers = %q", got)
	}
}

func TestInvalidAddressIsRejected(t *testing.T) {
	var calls [][]string
	client := hyprctl.New(fakeHypr("", &calls))
	for _, address := range []string{"", "x; rm -rf", "address:"} {
		if err := FocusWindow(context.Background(), client, address); err == nil {
			t.Fatalf("address %q accepted", address)
		}
	}
	if len(calls) != 0 {
		t.Fatalf("calls = %q", calls)
	}
}
