//go:build tetra_swo84_diagnostic

package surface2frame_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/internal/evidencestop"
	frame "tetra_language/internal/surface2frame"
)

func TestReleaseCounterV2CandidateCompileAndSimulatedState(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires Linux x64")
	}
	root := repositoryRoot(t)
	entry := filepath.Join(root, "internal", "surface2frame", "testdata", "swo84_counter_v2", "counter.tetra")
	original, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	options := compiler.BuildOptions{DependencyRoots: []compiler.ModuleRoot{{Root: root}}, Jobs: 1}
	if _, err := compiler.BuildFileWithStatsOpt(entry, filepath.Join(dir, "native-unrun"), "linux-x64", options); err != nil {
		t.Fatalf("build candidate native entry (not launched): %v", err)
	}

	controlEntry := filepath.Join(dir, "swo84_counter_v2", "counter.tetra")
	if err := os.MkdirAll(filepath.Dir(controlEntry), 0o700); err != nil {
		t.Fatal(err)
	}
	needle := []byte("func main() -> Int\n")
	if bytes.Count(original, needle) != 1 {
		t.Fatal("candidate no longer has one native entry")
	}
	control := bytes.Replace(original, needle, []byte("func native_entry() -> Int\n"), 1)
	if err := os.WriteFile(controlEntry, append(control, simulatedCounterMain...), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "simulated-counter-control")
	if _, err := compiler.BuildFileWithStatsOpt(controlEntry, binary, "linux-x64", options); err != nil {
		t.Fatalf("build simulated state and scene control: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary)
	cmd.Env = []string{}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := evidencestop.Run(cmd); err != nil {
		t.Fatalf("simulated control: %v: %s", err, stderr.Bytes())
	}
	decoded, err := frame.Decode(stdout.Bytes())
	if err != nil {
		t.Fatalf("decode simulated final scene packet: %v", err)
	}
	if decoded.WindowID != 1 || decoded.Width26_6 != 400*64 || decoded.Height26_6 != 240*64 ||
		decoded.Scale26_6 != 64 || decoded.Scene.NodeCount != 15 {
		t.Fatalf("unexpected simulated final scene packet: window=%d size=%dx%d scale=%d nodes=%d",
			decoded.WindowID, decoded.Width26_6, decoded.Height26_6, decoded.Scale26_6, decoded.Scene.NodeCount)
	}
	for _, text := range []string{"Surface Release Counter", "Count", "Key", "Saved"} {
		if !bytes.Contains(decoded.Scene.Text, []byte(text)) {
			t.Errorf("simulated scene is missing %q", text)
		}
	}
	t.Log("native entry compiled but was not run; only simulated state and headless scene control ran")
}

const simulatedCounterMain = `
func main() -> Int
uses alloc, capability, io, mem, surface:
    var state: Counter = init()
    let pointer: Int = packet.event_pointer_up()
    let key: Int = packet.event_key_down()
    let resize: Int = packet.event_resize()
    let close: Int = packet.event_close()
    let wrong_window: scene.UiEvent = scene.ui_event(pointer, 2, 1, 48 * 64, 96 * 64, 0, 1, 1)
    let click: scene.UiEvent = scene.ui_event(pointer, 1, 1, 48 * 64, 96 * 64, 0, 1, 1)
    let space: scene.UiEvent = scene.ui_event(key, 1, 32, 0, 0, 0, 2, 0)
    let upper_r: scene.UiEvent = scene.ui_event(key, 1, 82, 0, 0, 1, 2, 0)
    let geometry: scene.UiEvent = scene.ui_event(resize, 1, 0, 400 * 64, 240 * 64, 0, 0, 0)
    let wrong_geometry: scene.UiEvent = scene.ui_event(resize, 1, 0, 400 * 64, 241 * 64, 0, 0, 0)
    let close_event: scene.UiEvent = scene.ui_event(close, 1, 0, 0, 0, 0, 0, 0)
    if advance_host(state, wrong_window, 1) != 0 || advance_host(state, space, 1) != -1 ||
       advance_host(state, close_event, 1) != -1 || outcome(state) != 31 || state.order != 1:
        return 2
    if advance_host(state, click, 1) != 1 || state.presses != 1 || state.count != 1 ||
       state.status != 1 || state.order != 2:
        return 3
    var manual: Counter = state
    if advance_host(manual, upper_r, 1) != 1 || manual.count != 0 || manual.resets != 1 ||
       manual.keys != 1 || manual.status != 2 || advance_internal_reset(manual) != -1:
        return 4
    if advance_host(state, space, 1) != 1 || state.keys != 1 || state.count != 2 ||
       state.order != 3 || advance_host(state, wrong_geometry, 1) != -1:
        return 5
    if advance_host(state, geometry, 1) != 1 || state.order != 4 || outcome(state) != 31 ||
       state.width != 400 || state.height != 240 || state.count != 2:
        return 6
    if advance_internal_reset(state) != 0 || state.order != 5 || state.resets != 1 ||
       state.count != 0 || state.status != 2 || state.keys != 1 ||
       advance_internal_reset(state) != -1 || outcome(state) != 31:
        return 7
    if advance_host(state, close_event, 1) != 0 || outcome(state) != 1:
        return 8
    var app: runtime.App = runtime.app_init()
    var pixels: []u8 = core.make_u8(400 * 240 * 4)
    if runtime.open_headless(app, pixels, 400, 240) != scene.error_ok():
        return 9
    let build_status: Int = render_counter(app, state)
    if build_status != scene.error_ok():
        return 100 + build_status
    var bounds: []i32 = core.make_i32(4)
    if runtime.node_box(app, scene.key(1, 8), bounds) != scene.error_ok() ||
       bounds[0] != 32 * 64 || bounds[1] != 96 * 64 ||
       bounds[2] != 160 * 64 || bounds[3] != 48 * 64:
        return 11
    if runtime.node_box(app, scene.key(1, 11), bounds) != scene.error_ok() ||
       bounds[0] != 44 * 64 || bounds[1] != 172 * 64 ||
       bounds[2] != 48 * 64 || bounds[3] != 8 * 64:
        return 12
    if runtime.headless_channel(app, 36, 104, 0) != 212 ||
       runtime.headless_channel(app, 118, 60, 1) != 174 ||
       runtime.headless_channel(app, 126, 60, 1) != 24 ||
       runtime.headless_channel(app, 145, 80, 2) != 210 ||
       runtime.headless_channel(app, 80, 175, 1) != 174 ||
       runtime.headless_channel(app, 94, 175, 1) != 36:
        return 13
    let frame: []u8 = scene_packet(app.window)
    if frame.len == 0 || runtime.close(app) != scene.error_ok():
        return 14
    print(frame)
    return 0
`
