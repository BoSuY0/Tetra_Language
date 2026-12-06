package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const canonicalStudioEditorText = "module studio.main\n\nfunc main() -> Int:\n    return 42"

const studioATSPIProcessPreamble = `
import gi, sys
gi.require_version('Gio', '2.0')
from gi.repository import Gio, GLib

target_pid = int(sys.argv[1])
call_flags = Gio.DBusCallFlags.NONE
session = Gio.bus_get_sync(Gio.BusType.SESSION, None)
address = session.call_sync(
    'org.a11y.Bus',
    '/org/a11y/bus',
    'org.a11y.Bus',
    'GetAddress',
    None,
    GLib.VariantType.new('(s)'),
    call_flags,
    4000,
    None,
).unpack()[0]
connection = Gio.DBusConnection.new_for_address_sync(
    address,
    Gio.DBusConnectionFlags.AUTHENTICATION_CLIENT | Gio.DBusConnectionFlags.MESSAGE_BUS_CONNECTION,
    None,
    None,
)
registry_root = '/org/a11y/atspi/accessible/root'
roots = connection.call_sync(
    'org.a11y.atspi.Registry',
    registry_root,
    'org.a11y.atspi.Accessible',
    'GetChildren',
    None,
    GLib.VariantType.new('(a(so))'),
    call_flags,
    4000,
    None,
).unpack()[0]
target_bus = None
target_root = None
for candidate_bus, candidate_root in roots:
    try:
        candidate_pid = connection.call_sync(
            'org.freedesktop.DBus',
            '/org/freedesktop/DBus',
            'org.freedesktop.DBus',
            'GetConnectionUnixProcessID',
            GLib.Variant('(s)', (candidate_bus,)),
            GLib.VariantType.new('(u)'),
            call_flags,
            4000,
            None,
        ).unpack()[0]
    except GLib.Error:
        continue
    if candidate_pid == target_pid:
        target_bus = candidate_bus
        target_root = candidate_root
        break
if target_bus is None:
    raise SystemExit(1)

def accessible_property(path, name):
    return connection.call_sync(
        target_bus,
        path,
        'org.freedesktop.DBus.Properties',
        'Get',
        GLib.Variant('(ss)', ('org.a11y.atspi.Accessible', name)),
        GLib.VariantType.new('(v)'),
        call_flags,
        4000,
        None,
    ).unpack()[0]

def target_nodes():
    pending = [target_root]
    while pending:
        path = pending.pop()
        name = accessible_property(path, 'Name') or ''
        yield path, name
        child_count = accessible_property(path, 'ChildCount')
        for index in range(child_count):
            child = connection.call_sync(
                target_bus,
                path,
                'org.a11y.atspi.Accessible',
                'GetChildAtIndex',
                GLib.Variant('(i)', (index,)),
                GLib.VariantType.new('((so))'),
                call_flags,
                4000,
                None,
            ).unpack()[0]
            pending.append(child[1])

def activate(path):
    return connection.call_sync(
        target_bus,
        path,
        'org.a11y.atspi.Action',
        'DoAction',
        GLib.Variant('(i)', (0,)),
        GLib.VariantType.new('(b)'),
        call_flags,
        4000,
        None,
    ).unpack()[0]
`

func runBoundedATSPIScript(python string, script string, pid int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, python, "-c", script, strconv.Itoa(pid)).CombinedOutput()
}

type realHyprlandInstance struct {
	Instance string `json:"instance"`
	PID      int    `json:"pid"`
	WLSocket string `json:"wl_socket"`
}

type realHyprlandClient struct {
	Address  string `json:"address"`
	Mapped   bool   `json:"mapped"`
	Size     []int  `json:"size"`
	Floating bool   `json:"floating"`
	Title    string `json:"title"`
	PID      int    `json:"pid"`
}

type realHyprlandSession struct {
	hyprctl       string
	instance      string
	waylandSocket string
	logPath       string
	process       *exec.Cmd
	waited        chan error
	stopped       bool
}

type synchronizedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (buffer *synchronizedBuffer) Write(value []byte) (int, error) {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.buffer.Write(value)
}

func (buffer *synchronizedBuffer) String() string {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.buffer.String()
}

func environmentWith(base []string, values ...string) []string {
	overrides := make(map[string]struct{}, len(values))
	for _, value := range values {
		if split := strings.IndexByte(value, '='); split > 0 {
			overrides[value[:split]] = struct{}{}
		}
	}
	result := make([]string, 0, len(base)+len(values))
	for _, value := range base {
		split := strings.IndexByte(value, '=')
		if split <= 0 {
			continue
		}
		if _, replaced := overrides[value[:split]]; !replaced {
			result = append(result, value)
		}
	}
	return append(result, values...)
}

func buildRealWaylandKeyboardClient(t *testing.T) string {
	t.Helper()
	compiler, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("C compiler is unavailable for the real Wayland virtual-keyboard client")
	}
	pkgConfig, err := exec.LookPath("pkg-config")
	if err != nil {
		t.Skip("pkg-config is unavailable for the real Wayland virtual-keyboard client")
	}
	flagsOutput, err := exec.Command(pkgConfig, "--cflags", "--libs", "wayland-client").CombinedOutput()
	if err != nil {
		t.Skipf("wayland-client development files are unavailable: %v (%s)", err, flagsOutput)
	}
	binary := filepath.Join(t.TempDir(), "tetra-wayland-virtual-keyboard")
	source := filepath.Join("testdata", "wayland_virtual_keyboard_v1.c")
	args := []string{"-std=c11", "-O2", "-Wall", "-Wextra", "-Werror", source, "-o", binary}
	args = append(args, strings.Fields(string(flagsOutput))...)
	if output, compileErr := exec.Command(compiler, args...).CombinedOutput(); compileErr != nil {
		t.Fatalf("compile real Wayland virtual-keyboard client: %v\n%s", compileErr, output)
	}
	return binary
}

func sendRealWaylandShortcut(t *testing.T, binary string, session *realHyprlandSession, shortcut string) {
	t.Helper()
	command := exec.Command(binary, shortcut)
	command.Env = environmentWith(os.Environ(),
		"WAYLAND_DISPLAY="+session.waylandSocket,
		"HYPRLAND_INSTANCE_SIGNATURE="+session.instance,
		"XDG_CURRENT_DESKTOP=Hyprland",
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("send %s through real Wayland virtual keyboard: %v\n%s", shortcut, err, output)
	}
}

func startRealNestedHyprland(t *testing.T) *realHyprlandSession {
	t.Helper()
	hyprland, err := exec.LookPath("Hyprland")
	if err != nil {
		t.Skip("Hyprland is unavailable")
	}
	hyprctl, err := exec.LookPath("hyprctl")
	if err != nil {
		t.Skip("hyprctl is unavailable")
	}
	dir := t.TempDir()
	configPath := filepath.Join(dir, "hyprland.conf")
	config := []byte(`monitor = ,800x800@60,0x0,1
general {
    gaps_in = 0
    gaps_out = 0
    border_size = 0
}
decoration {
    rounding = 0
    shadow { enabled = false }
    blur { enabled = false }
}
animations { enabled = false }
misc {
    disable_hyprland_logo = true
    disable_splash_rendering = true
}
`)
	if err := os.WriteFile(configPath, config, 0o600); err != nil {
		t.Fatalf("write nested Hyprland config: %v", err)
	}
	logPath := filepath.Join(dir, "hyprland.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatalf("create nested Hyprland log: %v", err)
	}
	command := exec.Command(hyprland, "--config", configPath)
	command.Stdout = logFile
	command.Stderr = logFile
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		t.Fatalf("start nested Hyprland: %v", err)
	}
	session := &realHyprlandSession{
		hyprctl: hyprctl,
		logPath: logPath,
		process: command,
		waited:  make(chan error, 1),
	}
	go func() {
		session.waited <- command.Wait()
		_ = logFile.Close()
	}()
	t.Cleanup(session.stop)

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case waitErr := <-session.waited:
			session.stopped = true
			raw, _ := os.ReadFile(logPath)
			t.Fatalf("nested Hyprland exited before publishing its instance: %v\n%s", waitErr, raw)
		default:
		}
		raw, listErr := exec.Command(hyprctl, "instances", "-j").Output()
		if listErr == nil {
			var instances []realHyprlandInstance
			if json.Unmarshal(raw, &instances) == nil {
				for _, instance := range instances {
					if instance.PID == command.Process.Pid && instance.Instance != "" && instance.WLSocket != "" {
						session.instance = instance.Instance
						session.waylandSocket = instance.WLSocket
						return session
					}
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	raw, _ := os.ReadFile(logPath)
	t.Fatalf("nested Hyprland never published an IPC instance for PID %d\n%s", command.Process.Pid, raw)
	return nil
}

func (session *realHyprlandSession) command(args ...string) *exec.Cmd {
	base := []string{"-i", session.instance}
	return exec.Command(session.hyprctl, append(base, args...)...)
}

func (session *realHyprlandSession) dispatch(name string, argument string) ([]byte, error) {
	if argument == "" {
		return session.command("dispatch", name).CombinedOutput()
	}
	return session.command("dispatch", name, argument).CombinedOutput()
}

func (session *realHyprlandSession) clientForPID(pid int) (realHyprlandClient, bool) {
	raw, err := session.command("clients", "-j").Output()
	if err != nil {
		return realHyprlandClient{}, false
	}
	var clients []realHyprlandClient
	if json.Unmarshal(raw, &clients) != nil {
		return realHyprlandClient{}, false
	}
	for _, client := range clients {
		if client.PID == pid && client.Title == "Tetra Studio" && client.Mapped {
			return client, true
		}
	}
	return realHyprlandClient{}, false
}

func (session *realHyprlandSession) stop() {
	if session == nil || session.stopped {
		return
	}
	session.stopped = true
	if session.instance != "" {
		_, _ = session.dispatch("exit", "")
	}
	select {
	case <-session.waited:
		return
	case <-time.After(10 * time.Second):
	}
	if session.process != nil && session.process.Process != nil {
		_ = session.process.Process.Kill()
	}
	select {
	case <-session.waited:
	case <-time.After(5 * time.Second):
	}
}

func writeSurfaceRunFixture(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "test", name+".tetra")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatalf("create source dir: %v", err)
	}
	if err := os.WriteFile(src, []byte("module test."+name+"\nfunc main() -> Int:\n    return 0\n"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	return src
}

func TestRunRejectsRemovedSurfaceHostIPCSidecar(t *testing.T) {
	t.Parallel()
	src := writeSurfaceRunFixture(t, "surface_host_removed")
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "linux-x64", "--surface-host", "wayland", src}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "removed") || !strings.Contains(stderr.String(), "Host ABI v2") {
		t.Fatalf("removed sidecar exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunRejectsRemovedSurfaceHostReport(t *testing.T) {
	t.Parallel()
	src := writeSurfaceRunFixture(t, "surface_host_report_removed")
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"run", "--target", "linux-x64", "--surface-host-report", filepath.Join(t.TempDir(), "host.json"), src}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "removed") || !strings.Contains(stderr.String(), "provenance") {
		t.Fatalf("removed host report exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfaceRunExecutesInProcessHostV2ApplicationDirectly(t *testing.T) {
	t.Parallel()
	src := writeSurfaceRunFixture(t, "surface_direct_run")
	var gotPath string
	invocation := defaultCLI()
	invocation.deps.execNativeProgram = func(path string, stdout io.Writer, stderr io.Writer) int {
		gotPath = path
		return 0
	}
	var stdout, stderr bytes.Buffer
	code := invocation.run([]string{"surface", "run", src}, &stdout, &stderr)
	if code != 0 || strings.TrimSpace(gotPath) == "" {
		t.Fatalf("direct Surface run exit=%d path=%q stdout=%q stderr=%q", code, gotPath, stdout.String(), stderr.String())
	}
}

func TestSurfaceRunRejectsLegacyHostReportAlias(t *testing.T) {
	t.Parallel()
	src := writeSurfaceRunFixture(t, "surface_alias_removed")
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"surface", "run", "--host-report", filepath.Join(t.TempDir(), "host.json"), src}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "removed") {
		t.Fatalf("legacy alias exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfaceStudioRealNiriCompositorCloseLifecycle(t *testing.T) {
	t.Parallel()
	if os.Getenv("TETRA_REAL_WAYLAND_E2E") != "1" {
		t.Skip("set TETRA_REAL_WAYLAND_E2E=1 to exercise the live compositor")
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" {
		t.Skip("live Wayland session is unavailable")
	}
	niri, err := exec.LookPath("niri")
	if err != nil {
		t.Skip("niri IPC is unavailable")
	}
	dir := t.TempDir()
	appDir := filepath.Join(dir, "StudioClose")
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"new", "surface-app", "--template", "studio", appDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("new Studio exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	binary := filepath.Join(dir, "studio-close")
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{
		"build", "--target", "linux-x64", "--allocator=arena", "-o", binary, appDir,
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("build Studio exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	command := exec.Command(binary)
	command.Dir = appDir
	var processOutput bytes.Buffer
	command.Stdout = &processOutput
	command.Stderr = &processOutput
	if err := command.Start(); err != nil {
		t.Fatalf("start Studio: %v", err)
	}
	finished := false
	defer func() {
		if !finished && command.Process != nil {
			_ = command.Process.Kill()
		}
	}()
	waited := make(chan error, 1)
	go func() { waited <- command.Wait() }()

	type niriWindow struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
		PID   int    `json:"pid"`
	}
	windowID := 0
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) && windowID == 0 {
		select {
		case waitErr := <-waited:
			finished = true
			t.Fatalf("Studio exited before publishing a compositor window: %v output=%q", waitErr, processOutput.String())
		default:
		}
		raw, listErr := exec.Command(niri, "msg", "-j", "windows").Output()
		if listErr == nil {
			var windows []niriWindow
			if json.Unmarshal(raw, &windows) == nil {
				for _, window := range windows {
					if window.PID == command.Process.Pid && window.Title == "Tetra Studio" {
						windowID = window.ID
						break
					}
				}
			}
		}
		if windowID == 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if windowID == 0 {
		wchan, _ := os.ReadFile(filepath.Join("/proc", strconv.Itoa(command.Process.Pid), "wchan"))
		stat, _ := os.ReadFile(filepath.Join("/proc", strconv.Itoa(command.Process.Pid), "stat"))
		windows, _ := exec.Command(niri, "msg", "-j", "windows").CombinedOutput()
		t.Fatalf("live compositor never published Studio PID %d; wchan=%q stat=%q windows=%s output=%q", command.Process.Pid, wchan, stat, windows, processOutput.String())
	}
	if output, err := exec.Command(niri, "msg", "action", "close-window", "--id", strconv.Itoa(windowID)).CombinedOutput(); err != nil {
		t.Fatalf("request compositor close for window %d: %v\n%s", windowID, err, output)
	}
	select {
	case err := <-waited:
		finished = true
		if err != nil {
			t.Fatalf("Studio did not exit cleanly after compositor close: %v output=%q", err, processOutput.String())
		}
	case <-time.After(20 * time.Second):
		wchan, _ := os.ReadFile(filepath.Join("/proc", strconv.Itoa(command.Process.Pid), "wchan"))
		stat, _ := os.ReadFile(filepath.Join("/proc", strconv.Itoa(command.Process.Pid), "stat"))
		windows, _ := exec.Command(niri, "msg", "-j", "windows").CombinedOutput()
		t.Fatalf("Studio ignored real compositor close for window %d: wchan=%q stat=%q windows=%s output=%q", windowID, wchan, stat, windows, processOutput.String())
	}
}

func TestSurfaceStudioRealWaylandCompact200PercentAccessibility(t *testing.T) {
	t.Parallel()
	if os.Getenv("TETRA_REAL_WAYLAND_E2E") != "1" {
		t.Skip("set TETRA_REAL_WAYLAND_E2E=1 to exercise the live compositor")
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" || os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("live Wayland/AT-SPI session is unavailable")
	}
	niri, err := exec.LookPath("niri")
	if err != nil {
		t.Skip("niri IPC is unavailable")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is unavailable for the libatspi query")
	}

	dir := t.TempDir()
	appDir := filepath.Join(dir, "StudioCompact")
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"new", "surface-app", "--template", "studio", appDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("new Studio exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	binary := filepath.Join(dir, "studio-compact")
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{
		"build", "--release", "--target", "linux-x64", "--allocator=arena", "-o", binary, appDir,
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("build Studio exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	state := []byte{'T', 'S', '2', 'S', 2, 0, 0, 1, 0, 1, 0, 0, 0, 55, 0, 0, byte(len(canonicalStudioEditorText)), 0, 0, 0}
	state = append(state, canonicalStudioEditorText...)
	if err := os.WriteFile(filepath.Join(appDir, ".tetra-surface-state-v2.tetra.studio.state"), state, 0o600); err != nil {
		t.Fatalf("seed canonical Studio state: %v", err)
	}

	command := exec.Command(binary)
	command.Dir = appDir
	var processOutput bytes.Buffer
	command.Stdout = &processOutput
	command.Stderr = &processOutput
	if err := command.Start(); err != nil {
		t.Fatalf("start Studio: %v", err)
	}
	finished := false
	defer func() {
		if !finished && command.Process != nil {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	}()

	type niriWindow struct {
		ID     int    `json:"id"`
		Title  string `json:"title"`
		PID    int    `json:"pid"`
		Layout struct {
			WindowSize []float64 `json:"window_size"`
		} `json:"layout"`
	}
	readWindow := func() (niriWindow, bool) {
		raw, listErr := exec.Command(niri, "msg", "-j", "windows").Output()
		if listErr != nil {
			return niriWindow{}, false
		}
		var windows []niriWindow
		if json.Unmarshal(raw, &windows) != nil {
			return niriWindow{}, false
		}
		for _, window := range windows {
			if window.PID == command.Process.Pid && window.Title == "Tetra Studio" {
				return window, true
			}
		}
		return niriWindow{}, false
	}

	var window niriWindow
	found := false
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if window, found = readWindow(); found {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatalf("live compositor never published compact Studio: output=%q", processOutput.String())
	}
	if output, err := exec.Command(niri, "msg", "action", "move-window-to-floating", "--id", strconv.Itoa(window.ID)).CombinedOutput(); err != nil {
		t.Fatalf("float Studio for exact target sizing: %v\n%s", err, output)
	}
	if output, err := exec.Command(niri, "msg", "action", "set-window-width", "--id", strconv.Itoa(window.ID), "320").CombinedOutput(); err != nil {
		t.Fatalf("resize Studio width: %v\n%s", err, output)
	}
	if output, err := exec.Command(niri, "msg", "action", "set-window-height", "--id", strconv.Itoa(window.ID), "640").CombinedOutput(); err != nil {
		t.Fatalf("resize Studio height: %v\n%s", err, output)
	}
	resized := false
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if current, ok := readWindow(); ok && len(current.Layout.WindowSize) == 2 && current.Layout.WindowSize[0] == 320 && current.Layout.WindowSize[1] == 640 {
			window = current
			resized = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !resized {
		current, _ := readWindow()
		t.Fatalf("Studio did not reach exact 320x640 Wayland size: %#v", current.Layout.WindowSize)
	}

	const atspiQuery = `
import gi
gi.require_version('Atspi', '2.0')
from gi.repository import Atspi
desktop = Atspi.get_desktop(0)
expected_name = 'module studio.main\n\nfunc main() -> Int:\n    return 42'
pending = []
for index in range(desktop.get_child_count()):
    app = desktop.get_child_at_index(index)
    if app and app.get_name() == 'Tetra Studio':
        pending.append(app)
matched = False
while pending:
    node = pending.pop()
    if node.get_name() == expected_name:
        rect = node.get_extents(Atspi.CoordType.WINDOW)
        if (rect.x, rect.y, rect.width, rect.height) == (48, 216, 272, 256):
            matched = True
            break
    for index in range(node.get_child_count()):
        child = node.get_child_at_index(index)
        if child:
            pending.append(child)
assert matched
`
	matched := false
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if output, queryErr := exec.Command(python, "-c", atspiQuery).CombinedOutput(); queryErr == nil {
			matched = true
			break
		} else if len(output) > 0 {
			processOutput.Write(output)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !matched {
		t.Fatalf("AT-SPI never exposed the canonical compact 200%% editor bounds; output=%q", processOutput.String())
	}
}

func TestSurfaceStudioRealHyprlandShortcutsClipboardAccessibilityAndClose(t *testing.T) {
	t.Parallel()
	if os.Getenv("TETRA_REAL_HYPRLAND_E2E") != "1" {
		t.Skip("set TETRA_REAL_HYPRLAND_E2E=1 to exercise a nested real Hyprland compositor")
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" || os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("parent Wayland/AT-SPI session is unavailable")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is unavailable for the exact AT-SPI query")
	}
	keyboardClient := buildRealWaylandKeyboardClient(t)
	wlCopy, err := exec.LookPath("wl-copy")
	if err != nil {
		t.Skip("wl-copy is unavailable for the real Wayland clipboard transfer")
	}
	wlPaste, err := exec.LookPath("wl-paste")
	if err != nil {
		t.Skip("wl-paste is unavailable for the real Wayland clipboard transfer")
	}

	dir := t.TempDir()
	appDir := filepath.Join(dir, "StudioCompactHyprland")
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"new", "surface-app", "--template", "studio", appDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("new Studio exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	binary := filepath.Join(dir, "studio-compact-hyprland")
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{
		"build", "--release", "--target", "linux-x64", "--allocator=arena", "-o", binary, appDir,
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("build Studio exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	state := []byte{'T', 'S', '2', 'S', 2, 0, 0, 1, 0, 1, 0, 0, 0, 55, 0, 0, byte(len(canonicalStudioEditorText)), 0, 0, 0}
	state = append(state, canonicalStudioEditorText...)
	statePath := filepath.Join(appDir, ".tetra-surface-state-v2.tetra.studio.state")
	if err := os.WriteFile(statePath, state, 0o600); err != nil {
		t.Fatalf("seed canonical Studio state: %v", err)
	}

	session := startRealNestedHyprland(t)
	command := exec.Command(binary)
	command.Dir = appDir
	command.Env = environmentWith(os.Environ(),
		"WAYLAND_DISPLAY="+session.waylandSocket,
		"HYPRLAND_INSTANCE_SIGNATURE="+session.instance,
		"XDG_CURRENT_DESKTOP=Hyprland",
	)
	var processOutput bytes.Buffer
	command.Stdout = &processOutput
	command.Stderr = &processOutput
	if err := command.Start(); err != nil {
		t.Fatalf("start Studio in nested Hyprland: %v", err)
	}
	finished := false
	waited := make(chan error, 1)
	go func() { waited <- command.Wait() }()
	defer func() {
		if !finished && command.Process != nil {
			_ = command.Process.Kill()
			<-waited
		}
	}()

	var client realHyprlandClient
	found := false
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case waitErr := <-waited:
			finished = true
			t.Fatalf("Studio exited before mapping in nested Hyprland: %v output=%q", waitErr, processOutput.String())
		default:
		}
		if client, found = session.clientForPID(command.Process.Pid); found {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatalf("nested Hyprland never mapped Studio PID %d; output=%q", command.Process.Pid, processOutput.String())
	}

	windowSelector := "address:" + client.Address
	if output, err := session.dispatch("focuswindow", windowSelector); err != nil {
		t.Fatalf("focus nested Studio: %v\n%s", err, output)
	}
	if output, err := session.dispatch("setfloating", windowSelector); err != nil {
		t.Fatalf("float nested Studio: %v\n%s", err, output)
	}
	if output, err := session.dispatch("resizewindowpixel", "exact 320 640,"+windowSelector); err != nil {
		t.Fatalf("resize nested Studio: %v\n%s", err, output)
	}
	resized := false
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if current, ok := session.clientForPID(command.Process.Pid); ok && len(current.Size) == 2 && current.Size[0] == 320 && current.Size[1] == 640 && current.Floating {
			client = current
			resized = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !resized {
		t.Fatalf("nested Studio did not reach exact floating 320x640 size: %#v", client)
	}
	activeRaw, err := session.command("activewindow", "-j").Output()
	if err != nil {
		t.Fatalf("query focused nested Studio: %v", err)
	}
	var active realHyprlandClient
	if json.Unmarshal(activeRaw, &active) != nil || active.PID != command.Process.Pid || active.Address != client.Address {
		t.Fatalf("nested Studio did not retain compositor focus: %s", activeRaw)
	}
	const studioReadyQuery = studioATSPIProcessPreamble + `
for path, name in target_nodes():
    if name == 'module studio.main\n\nfunc main() -> Int:\n    return 42':
        raise SystemExit(0)
raise SystemExit(1)
`
	studioReady := false
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if _, queryErr := runBoundedATSPIScript(python, studioReadyQuery, command.Process.Pid); queryErr == nil {
			studioReady = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !studioReady {
		t.Fatalf("PID-bound Studio editor never became ready for focused input; output=%q", processOutput.String())
	}
	sendRealWaylandShortcut(t, keyboardClient, session, "ctrl+p")
	const paletteQuery = studioATSPIProcessPreamble + `
matched = False
for path, name in target_nodes():
    if name.startswith('COMMAND PALETTE'):
        matched = True
        break
assert matched
`
	paletteOpened := false
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, queryErr := runBoundedATSPIScript(python, paletteQuery, command.Process.Pid); queryErr == nil {
			paletteOpened = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !paletteOpened {
		t.Fatalf("focused nested Studio shortcut did not open the command palette; output=%q", processOutput.String())
	}
	sendRealWaylandShortcut(t, keyboardClient, session, "ctrl+p")
	const paletteClosedQuery = studioATSPIProcessPreamble + `
for path, name in target_nodes():
    assert not name.startswith('COMMAND PALETTE')
`
	paletteClosed := false
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, queryErr := runBoundedATSPIScript(python, paletteClosedQuery, command.Process.Pid); queryErr == nil {
			paletteClosed = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !paletteClosed {
		t.Fatalf("focused nested Studio shortcut did not close the command palette")
	}
	sendRealWaylandShortcut(t, keyboardClient, session, "ctrl+shift+t")
	scaled := false
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		persistedState, readErr := os.ReadFile(statePath)
		if readErr == nil && len(persistedState) >= 10 && persistedState[9] == 2 {
			scaled = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !scaled {
		persistedState, _ := os.ReadFile(statePath)
		t.Fatalf("focused nested Studio shortcut did not persist 200%% text scale: persisted_state=%v output=%q", persistedState, processOutput.String())
	}

	const compactQuery = studioATSPIProcessPreamble + `
def component_extents(path):
    return connection.call_sync(
        target_bus,
        path,
        'org.a11y.atspi.Component',
        'GetExtents',
        GLib.Variant('(u)', (1,)),
        GLib.VariantType.new('((iiii))'),
        call_flags,
        4000,
        None,
    ).unpack()[0]

expected_name = 'module studio.main\n\nfunc main() -> Int:\n    return 42'
matched = False
for path, name in target_nodes():
    if name == expected_name and component_extents(path) == (48, 216, 272, 256):
        matched = True
        break
assert matched
print('exact compact 200% editor bounds: 48,216 272x256')
`
	matched := false
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if output, queryErr := runBoundedATSPIScript(python, compactQuery, command.Process.Pid); queryErr == nil {
			processOutput.Write(output)
			matched = true
			break
		} else if len(output) > 0 {
			processOutput.Write(output)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !matched {
		persistedState, _ := os.ReadFile(statePath)
		t.Fatalf("exact PID-bound AT-SPI query never exposed compact 200%% editor bounds; persisted_state=%v output=%q", persistedState, processOutput.String())
	}
	waitForExactNodeName := func(label string, expected string) {
		t.Helper()
		query := studioATSPIProcessPreamble + `
expected_name = ` + strconv.Quote(expected) + `
for path, name in target_nodes():
    if name == expected_name:
        raise SystemExit(0)
raise SystemExit(1)
`
		var lastOutput []byte
		matchedNode := false
		queryDeadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(queryDeadline) {
			var queryErr error
			lastOutput, queryErr = runBoundedATSPIScript(python, query, command.Process.Pid)
			if queryErr == nil {
				matchedNode = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !matchedNode {
			t.Fatalf("PID-bound Studio did not expose %s surface: atspi_output=%q process_output=%q", label, lastOutput, processOutput.String())
		}
	}

	sendRealWaylandShortcut(t, keyboardClient, session, "ctrl+2")
	waitForExactNodeName("dashboard", "DASHBOARD\n\nBuild                    Passing\nTests                    428\nCoverage                 94%\nLast deploy              2 min ago")
	sendRealWaylandShortcut(t, keyboardClient, session, "ctrl+3")
	waitForExactNodeName("settings", "SETTINGS\n\nCtrl+Shift+Y    Cycle theme\nCtrl+Shift+G    Cycle density\nCtrl+Shift+L    Cycle locale\nCtrl+Shift+T    Text 100% / 200%")
	sendRealWaylandShortcut(t, keyboardClient, session, "ctrl+pagedown")
	waitForExactNodeName("virtualized diagnostics page 5-8", "DIAGNOSTICS 5-8 / 16     Ctrl+PageDown\n\n05 assets ready\n06 a11y ready\n07 i18n ready\n08 motion ready")
	sendRealWaylandShortcut(t, keyboardClient, session, "ctrl+1")
	waitForExactNodeName("editor", canonicalStudioEditorText)

	sendRealWaylandShortcut(t, keyboardClient, session, "ctrl+a,ctrl+c")
	studioClipboardPublished := false
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		listTypes := exec.Command(wlPaste, "--list-types")
		listTypes.Env = environmentWith(os.Environ(),
			"WAYLAND_DISPLAY="+session.waylandSocket,
			"HYPRLAND_INSTANCE_SIGNATURE="+session.instance,
			"XDG_CURRENT_DESKTOP=Hyprland",
		)
		if typesOutput, typesErr := listTypes.CombinedOutput(); typesErr == nil && strings.Contains(string(typesOutput), "text/plain;charset=utf-8") {
			studioClipboardPublished = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !studioClipboardPublished {
		t.Fatalf("Studio did not publish its real Wayland clipboard offer; process_output=%q", processOutput.String())
	}
	clipboardContext, cancelClipboardRead := context.WithTimeout(context.Background(), 10*time.Second)
	clipboardRead := exec.CommandContext(clipboardContext, wlPaste, "--no-newline", "--type", "text/plain;charset=utf-8")
	clipboardRead.Env = environmentWith(os.Environ(),
		"WAYLAND_DISPLAY="+session.waylandSocket,
		"HYPRLAND_INSTANCE_SIGNATURE="+session.instance,
		"XDG_CURRENT_DESKTOP=Hyprland",
	)
	copiedText, clipboardReadErr := clipboardRead.CombinedOutput()
	cancelClipboardRead()
	if clipboardReadErr != nil || string(copiedText) != canonicalStudioEditorText {
		t.Fatalf("real Wayland clipboard copy mismatch: error=%v got=%q want=%q process_output=%q", clipboardReadErr, copiedText, canonicalStudioEditorText, processOutput.String())
	}

	const externalClipboardText = "Зовнішній буфер 👋"
	var clipboardOwnerOutput bytes.Buffer
	clipboardOwner := exec.Command(wlCopy, "--foreground", "--paste-once", "--type", "text/plain;charset=utf-8", externalClipboardText)
	clipboardOwner.Env = environmentWith(os.Environ(),
		"WAYLAND_DISPLAY="+session.waylandSocket,
		"HYPRLAND_INSTANCE_SIGNATURE="+session.instance,
		"XDG_CURRENT_DESKTOP=Hyprland",
	)
	clipboardOwner.Stdout = &clipboardOwnerOutput
	clipboardOwner.Stderr = &clipboardOwnerOutput
	if err := clipboardOwner.Start(); err != nil {
		t.Fatalf("start external real Wayland clipboard owner: %v", err)
	}
	clipboardOwnerWaited := make(chan error, 1)
	go func() { clipboardOwnerWaited <- clipboardOwner.Wait() }()
	clipboardOwnerFinished := false
	defer func() {
		if !clipboardOwnerFinished && clipboardOwner.Process != nil {
			_ = clipboardOwner.Process.Kill()
			<-clipboardOwnerWaited
		}
	}()

	clipboardPublished := false
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case ownerErr := <-clipboardOwnerWaited:
			clipboardOwnerFinished = true
			t.Fatalf("external Wayland clipboard owner exited before paste: %v output=%q", ownerErr, clipboardOwnerOutput.String())
		default:
		}
		listTypes := exec.Command(wlPaste, "--list-types")
		listTypes.Env = clipboardOwner.Env
		if typesOutput, typesErr := listTypes.CombinedOutput(); typesErr == nil && strings.Contains(string(typesOutput), "text/plain;charset=utf-8") {
			clipboardPublished = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !clipboardPublished {
		t.Fatalf("external Wayland clipboard offer was not published; output=%q", clipboardOwnerOutput.String())
	}
	sendRealWaylandShortcut(t, keyboardClient, session, "ctrl+a,ctrl+v")

	externalClipboardQuery := studioATSPIProcessPreamble + `
expected_name = ` + strconv.Quote(externalClipboardText) + `
for path, name in target_nodes():
    if name == expected_name:
        raise SystemExit(0)
raise SystemExit(1)
`
	pasted := false
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if _, queryErr := runBoundedATSPIScript(python, externalClipboardQuery, command.Process.Pid); queryErr == nil {
			pasted = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !pasted {
		t.Fatalf("real Wayland clipboard paste did not reach the PID-bound Studio editor; process_output=%q clipboard_output=%q", processOutput.String(), clipboardOwnerOutput.String())
	}
	select {
	case ownerErr := <-clipboardOwnerWaited:
		clipboardOwnerFinished = true
		if ownerErr != nil {
			t.Fatalf("external Wayland clipboard owner failed after paste: %v output=%q", ownerErr, clipboardOwnerOutput.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("external Wayland clipboard owner did not observe the real paste request")
	}

	if output, err := session.dispatch("closewindow", windowSelector); err != nil {
		t.Fatalf("close focused nested Studio: %v\n%s", err, output)
	}
	select {
	case waitErr := <-waited:
		finished = true
		if waitErr != nil {
			t.Fatalf("Studio did not exit cleanly after real nested compositor close: %v output=%q", waitErr, processOutput.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("Studio ignored real nested compositor close; output=%q", processOutput.String())
	}
}

func TestSurfaceStudioRealOrcaNavigatesAndActivatesCommandPalette(t *testing.T) {
	t.Parallel()
	if os.Getenv("TETRA_REAL_ORCA_E2E") != "1" {
		t.Skip("set TETRA_REAL_ORCA_E2E=1 to exercise a real Orca navigation/action journey")
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" || os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("parent Wayland/AT-SPI session is unavailable")
	}
	orcaRoot := os.Getenv("TETRA_ORCA_ROOT")
	if orcaRoot == "" {
		t.Skip("set TETRA_ORCA_ROOT to an installed or unpacked Orca filesystem root")
	}
	orcaRoot, err := filepath.Abs(orcaRoot)
	if err != nil {
		t.Fatalf("resolve Orca root: %v", err)
	}
	orcaBinary := filepath.Join(orcaRoot, "usr", "bin", "orca")
	if info, statErr := os.Stat(orcaBinary); statErr != nil || info.IsDir() {
		t.Skipf("Orca executable is unavailable under %s", orcaRoot)
	}
	packageMatches, globErr := filepath.Glob(filepath.Join(orcaRoot, "usr", "lib", "python*", "site-packages", "orca"))
	if globErr != nil || len(packageMatches) != 1 {
		t.Skipf("Orca Python package root is ambiguous under %s: matches=%v error=%v", orcaRoot, packageMatches, globErr)
	}
	orcaPythonPath := filepath.Dir(packageMatches[0])
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is unavailable for the PID-bound AT-SPI assertions")
	}
	busctl, err := exec.LookPath("busctl")
	if err != nil {
		t.Skip("busctl is unavailable for Orca's real remote ObjectNavigator API")
	}
	if exec.Command(busctl, "--user", "status", "org.gnome.Orca.Service").Run() == nil {
		t.Skip("an existing Orca service is active; refusing to replace a user-owned screen-reader process")
	}

	var orcaOutput synchronizedBuffer
	orcaCommand := exec.Command(orcaBinary, "--replace", "--debug", "--debug-file", "/dev/stderr")
	orcaCommand.Env = environmentWith(os.Environ(),
		"PYTHONDONTWRITEBYTECODE=1",
		"PYTHONPATH="+orcaPythonPath,
		"XDG_DATA_DIRS="+filepath.Join(orcaRoot, "usr", "share")+":/usr/local/share:/usr/share",
	)
	orcaCommand.Stdout = &orcaOutput
	orcaCommand.Stderr = &orcaOutput
	if err := orcaCommand.Start(); err != nil {
		t.Fatalf("start real Orca: %v", err)
	}
	orcaFinished := false
	orcaWaited := make(chan error, 1)
	go func() { orcaWaited <- orcaCommand.Wait() }()
	defer func() {
		if orcaFinished || orcaCommand.Process == nil {
			return
		}
		_, _ = exec.Command(busctl, "--user", "call", "org.gnome.Orca.Service", "/org/gnome/Orca/Service", "org.gnome.Orca.Service", "Quit").CombinedOutput()
		select {
		case <-orcaWaited:
			orcaFinished = true
			return
		case <-time.After(10 * time.Second):
		}
		_ = orcaCommand.Process.Kill()
		<-orcaWaited
		orcaFinished = true
	}()

	orcaReady := false
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case waitErr := <-orcaWaited:
			orcaFinished = true
			t.Fatalf("Orca exited before publishing its remote service: %v\n%s", waitErr, orcaOutput.String())
		default:
		}
		if output, callErr := exec.Command(busctl, "--user", "call", "org.gnome.Orca.Service", "/org/gnome/Orca/Service", "org.gnome.Orca.Service", "GetVersion").CombinedOutput(); callErr == nil && strings.HasPrefix(string(output), "s ") {
			orcaReady = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !orcaReady {
		t.Fatalf("Orca never published its remote service\n%s", orcaOutput.String())
	}

	dir := t.TempDir()
	appDir := filepath.Join(dir, "StudioOrca")
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"new", "surface-app", "--template", "studio", appDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("new Studio exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	binary := filepath.Join(dir, "studio-orca")
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{
		"build", "--release", "--target", "linux-x64", "--allocator=arena", "-o", binary, appDir,
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("build Studio exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	session := startRealNestedHyprland(t)
	command := exec.Command(binary)
	command.Dir = appDir
	command.Env = environmentWith(os.Environ(),
		"WAYLAND_DISPLAY="+session.waylandSocket,
		"HYPRLAND_INSTANCE_SIGNATURE="+session.instance,
		"XDG_CURRENT_DESKTOP=Hyprland",
	)
	var processOutput bytes.Buffer
	command.Stdout = &processOutput
	command.Stderr = &processOutput
	if err := command.Start(); err != nil {
		t.Fatalf("start Studio in nested Hyprland: %v", err)
	}
	finished := false
	waited := make(chan error, 1)
	go func() { waited <- command.Wait() }()
	defer func() {
		if !finished && command.Process != nil {
			_ = command.Process.Kill()
			<-waited
		}
	}()

	var client realHyprlandClient
	found := false
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case waitErr := <-waited:
			finished = true
			t.Fatalf("Studio exited before mapping in nested Hyprland: %v output=%q", waitErr, processOutput.String())
		default:
		}
		if client, found = session.clientForPID(command.Process.Pid); found {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatalf("nested Hyprland never mapped Studio PID %d; output=%q", command.Process.Pid, processOutput.String())
	}
	windowSelector := "address:" + client.Address
	if output, focusErr := session.dispatch("focuswindow", windowSelector); focusErr != nil {
		t.Fatalf("focus nested Studio: %v\n%s", focusErr, output)
	}

	const studioReadyQuery = studioATSPIProcessPreamble + `
for path, name in target_nodes():
    if name == 'module studio.main\n\nfunc main() -> Int:\n    return 42':
        raise SystemExit(0)
raise SystemExit(1)
`
	studioReady := false
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if _, queryErr := runBoundedATSPIScript(python, studioReadyQuery, command.Process.Pid); queryErr == nil {
			studioReady = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !studioReady {
		t.Fatalf("PID-bound Studio editor never became ready for Orca; process_output=%q", processOutput.String())
	}

	navigatorFailure := ""
	orcaAcceptedFocus := false
	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		log := orcaOutput.String()
		if strings.Contains(log, "object:state-changed:focused") && strings.Contains(log, "Tetra Studio") && strings.Contains(log, "module studio.main") {
			orcaAcceptedFocus = true
			break
		}
		select {
		case waitErr := <-orcaWaited:
			orcaFinished = true
			t.Fatalf("Orca exited before accepting canonical Studio focus: %v\n%s", waitErr, log)
		default:
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !orcaAcceptedFocus {
		navigatorFailure = "Orca did not accept object:state-changed:focused for the canonical Studio editor"
	}
	runObjectNavigator := func(name string) {
		t.Helper()
		if navigatorFailure != "" {
			return
		}
		output, callErr := exec.Command(
			busctl,
			"--user",
			"call",
			"org.gnome.Orca.Service",
			"/org/gnome/Orca/Service/ObjectNavigator",
			"org.gnome.Orca.Module",
			"ExecuteCommand",
			"sb",
			name,
			"false",
		).CombinedOutput()
		if callErr != nil || strings.TrimSpace(string(output)) != "b true" {
			navigatorFailure = fmt.Sprintf("Orca ObjectNavigator %s failed: %v output=%q", name, callErr, output)
		}
	}
	runObjectNavigator("MoveToParent")
	runObjectNavigator("MoveToFirstChild")
	runObjectNavigator("MoveToNextSibling")
	runObjectNavigator("MoveToFirstChild")
	runObjectNavigator("PerformAction")

	const paletteQuery = studioATSPIProcessPreamble + `
for path, name in target_nodes():
    if name.startswith('COMMAND PALETTE'):
        raise SystemExit(0)
raise SystemExit(1)
`
	paletteOpened := false
	if navigatorFailure == "" {
		deadline = time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if _, queryErr := runBoundedATSPIScript(python, paletteQuery, command.Process.Pid); queryErr == nil {
				paletteOpened = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if output, closeErr := session.dispatch("closewindow", windowSelector); closeErr != nil {
		t.Fatalf("close Orca-driven Studio: %v\n%s", closeErr, output)
	}
	select {
	case waitErr := <-waited:
		finished = true
		if waitErr != nil {
			t.Fatalf("Studio did not exit cleanly after Orca journey: %v output=%q", waitErr, processOutput.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("Studio ignored compositor close after Orca journey; output=%q", processOutput.String())
	}

	if output, quitErr := exec.Command(busctl, "--user", "call", "org.gnome.Orca.Service", "/org/gnome/Orca/Service", "org.gnome.Orca.Service", "Quit").CombinedOutput(); quitErr != nil || strings.TrimSpace(string(output)) != "b true" {
		t.Fatalf("request Orca shutdown: %v output=%q", quitErr, output)
	}
	select {
	case waitErr := <-orcaWaited:
		orcaFinished = true
		if waitErr != nil {
			t.Fatalf("Orca did not exit cleanly after the real journey: %v\n%s", waitErr, orcaOutput.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("Orca did not shut down after the real journey\n%s", orcaOutput.String())
	}

	log := orcaOutput.String()
	filteredEvidence := func(value string) string {
		var evidence strings.Builder
		for _, line := range strings.Split(value, "\n") {
			if strings.Contains(line, "Tetra Studio") ||
				strings.Contains(line, "window:activate") ||
				strings.Contains(line, "state-changed:focused") ||
				strings.Contains(line, "OBJECT NAVIGATOR") ||
				strings.Contains(line, "FOCUS MANAGER") ||
				strings.Contains(line, "UnknownMethod") ||
				strings.Contains(line, "Command palette") {
				evidence.WriteString(line)
				evidence.WriteByte('\n')
			}
		}
		return evidence.String()
	}
	if navigatorFailure != "" {
		t.Fatalf("%s\n%s", navigatorFailure, filteredEvidence(log))
	}
	if !paletteOpened {
		t.Fatalf("real Orca navigation/action did not open the canonical command palette; process_output=%q\n%s", processOutput.String(), filteredEvidence(log))
	}
	for _, marker := range []string{
		"window:activate",
		"object:state-changed:focused",
		"SCRIPT: Tetra Studio",
		"OBJECT NAVIGATOR: move_to_parent",
		"OBJECT NAVIGATOR: move_to_first_child",
		"OBJECT NAVIGATOR: move_to_next_sibling",
		"OBJECT NAVIGATOR: perform_action",
		"Command palette        Ctrl+P",
	} {
		if !strings.Contains(log, marker) {
			t.Fatalf("real Orca evidence is missing %q\n%s", marker, filteredEvidence(log))
		}
	}
	t.Logf("real Orca 50.2 accepted focused Studio, navigated to Command palette, and activated its canonical AT-SPI action")
}

func TestSurfaceStudioRealWaylandATSPIActionPacesAnimation(t *testing.T) {
	t.Parallel()
	if os.Getenv("TETRA_REAL_WAYLAND_E2E") != "1" {
		t.Skip("set TETRA_REAL_WAYLAND_E2E=1 to exercise the live compositor")
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" || os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("live Wayland/AT-SPI session is unavailable")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is unavailable for the libatspi action")
	}

	dir := t.TempDir()
	appDir := filepath.Join(dir, "StudioMotion")
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"new", "surface-app", "--template", "studio", appDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("new Studio exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	binary := filepath.Join(dir, "studio-motion")
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{
		"build", "--target", "linux-x64", "--allocator=arena", "-o", binary, appDir,
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("build Studio exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	command := exec.Command(binary)
	command.Dir = appDir
	var processOutput bytes.Buffer
	command.Stdout = &processOutput
	command.Stderr = &processOutput
	if err := command.Start(); err != nil {
		t.Fatalf("start Studio: %v", err)
	}
	finished := false
	waited := make(chan error, 1)
	go func() { waited <- command.Wait() }()
	defer func() {
		if !finished && command.Process != nil {
			_ = command.Process.Kill()
			<-waited
		}
	}()

	const activateInspector = studioATSPIProcessPreamble + `
for path, name in target_nodes():
    if name == 'Inspector':
        assert activate(path)
        raise SystemExit(0)
raise SystemExit(1)
`
	inspectorActivated := false
	inspectorDeadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(inspectorDeadline) {
		if output, actionErr := runBoundedATSPIScript(python, activateInspector, command.Process.Pid); actionErr == nil {
			inspectorActivated = true
			break
		} else if len(output) > 0 {
			processOutput.Write(output)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !inspectorActivated {
		t.Fatalf("AT-SPI never exposed the production Inspector action: output=%q", processOutput.String())
	}

	const activatePalette = studioATSPIProcessPreamble + `
for path, name in target_nodes():
    if name == 'Command palette        Ctrl+P':
        assert activate(path)
        raise SystemExit(0)
raise SystemExit(1)
`
	activated := false
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case waitErr := <-waited:
			finished = true
			t.Fatalf("Studio exited before AT-SPI palette action: %v output=%q", waitErr, processOutput.String())
		default:
		}
		if output, actionErr := runBoundedATSPIScript(python, activatePalette, command.Process.Pid); actionErr == nil {
			activated = true
			break
		} else if len(output) > 0 {
			processOutput.Write(output)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !activated {
		t.Fatalf("AT-SPI never exposed the production command-palette action: output=%q", processOutput.String())
	}

	select {
	case waitErr := <-waited:
		finished = true
		t.Fatalf("Studio exited during the real animated palette frame sequence: %v output=%q", waitErr, processOutput.String())
	case <-time.After(time.Second):
	}

	const paletteVisible = studioATSPIProcessPreamble + `
for path, name in target_nodes():
    if 'COMMAND PALETTE' in name:
        raise SystemExit(0)
raise SystemExit(1)
`
	paletteRemainedVisible := false
	var paletteVisibleOutput []byte
	paletteVisibleDeadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(paletteVisibleDeadline) {
		output, queryErr := runBoundedATSPIScript(python, paletteVisible, command.Process.Pid)
		paletteVisibleOutput = output
		if queryErr == nil {
			paletteRemainedVisible = true
			break
		}
		select {
		case waitErr := <-waited:
			finished = true
			t.Fatalf("Studio exited before the canonical palette tree was observable: %v output=%s process=%q", waitErr, output, processOutput.String())
		default:
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !paletteRemainedVisible {
		t.Fatalf("animated palette did not remain in the canonical AT-SPI tree: output=%s process=%q", paletteVisibleOutput, processOutput.String())
	}

	const verifiedRenderer = studioATSPIProcessPreamble + `
for path, name in target_nodes():
    if 'renderer=' in name:
        print(name)
    fields = {}
    for part in name.split():
        if '=' in part:
            key, value = part.split('=', 1)
            fields[key] = value
    if fields.get('renderer') == '1' and fields.get('equivalent') == '1' and fields.get('device') == '0' and fields.get('probe_status') == '1' and fields.get('policy') == '0':
        cpu_us = int(fields.get('cpu_us', '0'))
        gpu_us = int(fields.get('gpu_us', '0'))
        if gpu_us > 0 and gpu_us * 10 <= cpu_us * 9:
            raise SystemExit(0)
raise SystemExit(1)
`
	verified := false
	var verifiedOutput []byte
	verifiedDeadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(verifiedDeadline) {
		output, queryErr := runBoundedATSPIScript(python, verifiedRenderer, command.Process.Pid)
		verifiedOutput = output
		if queryErr == nil {
			verified = true
			break
		}
		select {
		case waitErr := <-waited:
			finished = true
			t.Fatalf(
				"Studio exited before the measured Vulkan probe completed: %v output=%s process=%q",
				waitErr,
				output,
				processOutput.String(),
			)
		default:
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !verified {
		t.Fatalf(
			"animated Studio did not expose one byte-equivalent measured Vulkan probe before timeout: output=%s process=%q",
			verifiedOutput,
			processOutput.String(),
		)
	}
	t.Logf("verified real Studio measured Vulkan promotion: %s", strings.TrimSpace(string(verifiedOutput)))
}
