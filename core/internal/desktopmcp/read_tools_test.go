package desktopmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/migueel15/Zenda/core/internal/clipboard"
)

const monitorsJSON = `[
  {"name":"DP-1","description":"Dell","width":3840,"height":2160,"x":0,"y":0,"scale":2,"focused":true,"activeWorkspace":{"id":1,"name":"1"}},
  {"name":"HDMI-A-1","description":"TV","width":1920,"height":1080,"x":1920,"y":0,"scale":1,"focused":false,"activeWorkspace":{"id":2,"name":"2"}}
]`

const windowsJSON = `[
  {"address":"0xabc","class":"kitty","title":"term","workspace":{"id":1,"name":"1"},"monitor":0,"at":[100,200],"size":[800,600],"floating":false,"focusHistoryID":0},
  {"address":"0xdef","class":"firefox","title":"web","workspace":{"id":2,"name":"2"},"monitor":1,"at":[2000,100],"size":[1200,800],"floating":true,"focusHistoryID":1}
]`

const activeWindowJSON = `{"address":"0xabc","class":"kitty","title":"term","workspace":{"id":1,"name":"1"},"monitor":0,"at":[100,200],"size":[800,600],"floating":false,"focusHistoryID":0}`

type fakeDesktop struct {
	replies map[string][]byte
	png     []byte
	calls   [][]string
}

func (f *fakeDesktop) run(_ context.Context, _ io.Reader, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	if name == "grim" {
		return f.png, nil
	}
	key := name + " " + strings.Join(args, " ")
	if reply, ok := f.replies[key]; ok {
		return reply, nil
	}
	return nil, fmt.Errorf("unexpected command: %s", key)
}

func newFake(t *testing.T) *fakeDesktop {
	t.Helper()
	image := image.NewNRGBA(image.Rect(0, 0, 100, 50))
	var data bytes.Buffer
	if err := png.Encode(&data, image); err != nil {
		t.Fatal(err)
	}
	return &fakeDesktop{
		png: data.Bytes(),
		replies: map[string][]byte{
			"hyprctl -j monitors all": []byte(monitorsJSON),
			"hyprctl -j clients":      []byte(windowsJSON),
			"hyprctl -j activewindow": []byte(activeWindowJSON),
		},
	}
}

func call(t *testing.T, tools []Tool, name, arguments string) (Result, error) {
	t.Helper()
	for _, tool := range tools {
		if tool.Name == name {
			return tool.Handler(context.Background(), json.RawMessage(arguments))
		}
	}
	t.Fatalf("tool %q not found", name)
	return Result{}, nil
}

func resultText(t *testing.T, result Result) string {
	t.Helper()
	return contentText(t, result.Content)
}

func contentText(t *testing.T, contents []Content) string {
	t.Helper()
	if len(contents) == 0 {
		t.Fatal("result has no content")
	}
	return contents[0].Text
}

func TestMonitorsTool(t *testing.T) {
	fake := newFake(t)
	tools := ReadTools(Deps{Hyprctl: fake.run})
	result, err := call(t, tools, "desktop_monitors", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Monitors []monitorView `json:"monitors"`
	}
	if err := json.Unmarshal([]byte(resultText(t, result)), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Monitors) != 2 {
		t.Fatalf("monitors = %#v", view.Monitors)
	}
	first := view.Monitors[0]
	if first.Name != "DP-1" || first.Width != 3840 || first.Scale != 2 || !first.Focused || first.ActiveWorkspace.Name != "1" {
		t.Fatalf("monitor = %#v", first)
	}
}

func TestWindowsToolFiltersByMonitor(t *testing.T) {
	fake := newFake(t)
	tools := ReadTools(Deps{Hyprctl: fake.run})

	result, err := call(t, tools, "desktop_windows", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	var all struct {
		Windows []windowView `json:"windows"`
	}
	if err := json.Unmarshal([]byte(resultText(t, result)), &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Windows) != 2 || all.Windows[0].Monitor != "DP-1" || !all.Windows[0].Focused || all.Windows[1].Monitor != "HDMI-A-1" {
		t.Fatalf("windows = %#v", all.Windows)
	}

	for _, filter := range []string{"HDMI-A-1", "1"} {
		result, err = call(t, tools, "desktop_windows", `{"monitor":"`+filter+`"}`)
		if err != nil {
			t.Fatal(err)
		}
		var filtered struct {
			Windows []windowView `json:"windows"`
		}
		if err := json.Unmarshal([]byte(resultText(t, result)), &filtered); err != nil {
			t.Fatal(err)
		}
		if len(filtered.Windows) != 1 || filtered.Windows[0].Address != "0xdef" {
			t.Fatalf("filter %q = %#v", filter, filtered.Windows)
		}
	}

	if _, err := call(t, tools, "desktop_windows", `{"monitor":"missing"}`); err == nil {
		t.Fatal("unknown monitor accepted")
	}
}

func TestActiveWindowTool(t *testing.T) {
	fake := newFake(t)
	tools := ReadTools(Deps{Hyprctl: fake.run})
	result, err := call(t, tools, "desktop_active_window", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	var window windowView
	if err := json.Unmarshal([]byte(resultText(t, result)), &window); err != nil {
		t.Fatal(err)
	}
	if window.Address != "0xabc" || window.Monitor != "DP-1" || !window.Focused || window.Size != (dimensions{Width: 800, Height: 600}) {
		t.Fatalf("window = %#v", window)
	}
}

func TestScreenshotUsesFocusedMonitorAndShrinks(t *testing.T) {
	fake := newFake(t)
	tools := ReadTools(Deps{Hyprctl: fake.run, Run: fake.run})
	result, err := call(t, tools, "desktop_screenshot", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"grim", "-o", "DP-1", "-s", "0.8166", "-t", "png", "-"}
	if !slices.Equal(fake.calls[len(fake.calls)-1], want) {
		t.Fatalf("args = %q", fake.calls[len(fake.calls)-1])
	}
	image := result.Content[0]
	if image.Type != "image" || image.MimeType != "image/png" || image.Data == "" {
		t.Fatalf("image content = %#v", image)
	}
	text := contentText(t, result.Content[1:])
	if !strings.Contains(text, "monitor DP-1 at 0,0") || !strings.Contains(text, "100x50 px") {
		t.Fatalf("text = %q", text)
	}
}

func TestScreenshotFullResolutionAndWindow(t *testing.T) {
	fake := newFake(t)
	tools := ReadTools(Deps{Hyprctl: fake.run, Run: fake.run})
	if _, err := call(t, tools, "desktop_screenshot", `{"monitor":"HDMI-A-1","full_resolution":true}`); err != nil {
		t.Fatal(err)
	}
	want := []string{"grim", "-o", "HDMI-A-1", "-s", "1", "-t", "png", "-"}
	if !slices.Equal(fake.calls[len(fake.calls)-1], want) {
		t.Fatalf("args = %q", fake.calls[len(fake.calls)-1])
	}

	if _, err := call(t, tools, "desktop_screenshot", `{"window":"0xdef"}`); err != nil {
		t.Fatal(err)
	}
	want = []string{"grim", "-g", "2000,100,1200x800", "-s", "1", "-t", "png", "-"}
	if !slices.Equal(fake.calls[len(fake.calls)-1], want) {
		t.Fatalf("args = %q", fake.calls[len(fake.calls)-1])
	}
}

func TestScreenshotRegionUsesMonitorScale(t *testing.T) {
	fake := newFake(t)
	tools := ReadTools(Deps{Hyprctl: fake.run, Run: fake.run})
	if _, err := call(t, tools, "desktop_screenshot", `{"region":{"x":0,"y":0,"width":800,"height":600}}`); err != nil {
		t.Fatal(err)
	}
	want := []string{"grim", "-g", "0,0,800x600", "-s", "1.96", "-t", "png", "-"}
	if !slices.Equal(fake.calls[len(fake.calls)-1], want) {
		t.Fatalf("args = %q", fake.calls[len(fake.calls)-1])
	}
}

func TestScreenshotRejectsConflictingSelectors(t *testing.T) {
	fake := newFake(t)
	tools := ReadTools(Deps{Hyprctl: fake.run, Run: fake.run})
	if _, err := call(t, tools, "desktop_screenshot", `{"monitor":"DP-1","region":{"x":0,"y":0,"width":10,"height":10}}`); err == nil {
		t.Fatal("conflicting selectors accepted")
	}
	if _, err := call(t, tools, "desktop_screenshot", `{"region":{"x":0,"y":0,"width":0,"height":10}}`); err == nil {
		t.Fatal("empty region accepted")
	}
}

func TestClipboardReadsTextAndHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard.json")
	store := clipboard.Store{Path: path}
	now := time.Now()
	if err := store.Add("older", 10, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.Add("newer", 10, now); err != nil {
		t.Fatal(err)
	}
	fake := &fakeDesktop{replies: map[string][]byte{"wl-paste --type text --no-newline": []byte("current")}}
	tools := ReadTools(Deps{Run: fake.run, HistoryFile: path})

	result, err := call(t, tools, "desktop_clipboard", `{"history_limit":1}`)
	if err != nil {
		t.Fatal(err)
	}
	var view clipboardView
	if err := json.Unmarshal([]byte(resultText(t, result)), &view); err != nil {
		t.Fatal(err)
	}
	if view.Text != "current" || len(view.History) != 1 || view.History[0].Text != "newer" {
		t.Fatalf("view = %#v", view)
	}

	result, err = call(t, tools, "desktop_clipboard", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	view = clipboardView{}
	if err := json.Unmarshal([]byte(resultText(t, result)), &view); err != nil {
		t.Fatal(err)
	}
	if view.Text != "current" || view.History != nil {
		t.Fatalf("view = %#v", view)
	}

	if _, err := call(t, tools, "desktop_clipboard", `{"history_limit":101}`); err == nil {
		t.Fatal("oversized history accepted")
	}
}

func TestClipboardReportsUnavailableText(t *testing.T) {
	fake := &fakeDesktop{replies: map[string][]byte{}}
	tools := ReadTools(Deps{Run: fake.run})
	result, err := call(t, tools, "desktop_clipboard", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	var view clipboardView
	if err := json.Unmarshal([]byte(resultText(t, result)), &view); err != nil {
		t.Fatal(err)
	}
	if view.Unavailable == "" {
		t.Fatalf("view = %#v", view)
	}
}

func TestSettingsHideSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	data := "ZENDA_THEME=zenda-ice\n" + "DORLAB_API_KEY=top-secret\n" + "ZENDA_CLIPBOARD_MAX=20\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	tools := ReadTools(Deps{ConfigFile: path})
	result, err := call(t, tools, "zenda_settings", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	text := resultText(t, result)
	if !strings.Contains(text, "ZENDA_THEME") || !strings.Contains(text, "ZENDA_CLIPBOARD_MAX") {
		t.Fatalf("settings = %q", text)
	}
	if strings.Contains(text, "DORLAB_API_KEY") || strings.Contains(text, "top-secret") {
		t.Fatalf("secret exposed: %q", text)
	}
}

func TestToolsRejectUnknownArguments(t *testing.T) {
	fake := newFake(t)
	tools := ReadTools(Deps{Hyprctl: fake.run})
	if _, err := call(t, tools, "desktop_windows", `{"screen":"DP-1"}`); err == nil {
		t.Fatal("unknown argument accepted")
	}
}
