package compiler_test

import "testing"

// A Surface application that prefers the GPU presents every frame through
// the Vulkan device when one exists and keeps the device across static
// frames. Without a device the same application renders on the CPU.
func TestSurfaceRuntimePrefersVulkanPresenterHeadless(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.morph as morph
import lib.core.surface_runtime as runtime

struct State:
    clicks: Int
    revision: Int

enum Action:
    case press

func init() -> State:
    return State(clicks: 0, revision: 0)

func update(state: inout State, action: Action) -> scene.UpdateResult:
    state.clicks = state.clicks + 1
    state.revision = state.revision + 1
    return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)

func view(state: borrow State, window: inout scene.WindowRuntime) -> Int
uses alloc, mem:
    var token_words: []i32 = core.make_i32(morph.precision_token_word_count())
    var layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var slots: []i32 = core.make_i32(morph.ui_stack_capacity())
    var epochs: []i32 = core.make_i32(morph.ui_stack_capacity())
    let tokens: morph.TokenTable = morph.precision_token_table(token_words)
    var ui: morph.Ui = morph.ui_init(
        tokens,
        layout_words,
        slots,
        epochs,
        morph.theme_light_id(),
        morph.contrast_standard_id(),
        morph.density_normal_id(),
        65536
    )
    if !morph.ui_begin(window, ui, morph.ui_key(1)):
        return 0
    let pad: morph.UiBox = morph.ui_box_pad(morph.ui_box_fill(), morph.px(24), morph.px(24))
    if !morph.ui_column(window, ui, morph.ui_key(2), morph.ui_box_gap(pad, morph.px(12))):
        return 0
    let title: scene.NodeRef = morph.ui_heading(
        window,
        ui,
        morph.ui_key(3),
        "GPU frame",
        morph.ui_box_text()
    )
    var note_text: String = "Vulkan or CPU"
    if state.clicks > 0:
        note_text = "Pressed once"
    let note: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(4),
        note_text,
        morph.ui_box_text()
    )
    let button_box: morph.UiBox = morph.ui_box_fixed(morph.px(160), morph.px(36))
    let button: scene.NodeRef = morph.ui_button_primary(
        window,
        ui,
        morph.ui_key(5),
        "Press",
        1,
        button_box
    )
    if scene.node_ref_is_none(title) || scene.node_ref_is_none(note):
        return 0
    if scene.node_ref_is_none(button):
        return 0
    if morph.ui_pop(ui) != scene.error_ok():
        return 0
    return morph.ui_end(window, ui)

// Opens a headless application in the given GPU mode, draws two frames with
// a press between them and reports the backend of each frame in out[0..1],
// gpu_ready in out[2] and the diagnostic in out[3]. The application moves
// into a local so the view commits into the same scene the runtime presents.
func drive(app: inout runtime.App, pixels: []u8, mode: Int, out: inout []i32) -> Int
uses alloc, capability, mem, surface:
    var local: runtime.App = app
    var state: State = init()
    let status: Int = drive_local(local, pixels, mode, state, out)
    app = local
    return status

func drive_local(
    app: inout runtime.App,
    pixels: []u8,
    mode: Int,
    state: inout State,
    out: inout []i32
) -> Int
uses alloc, capability, mem, surface:
    if runtime.set_gpu_mode(app, mode) != scene.error_ok():
        return 1
    if runtime.gpu_mode(app) != mode:
        return 9
    if runtime.open_headless(app, pixels, 320, 240) != scene.error_ok():
        return 2
    if runtime.begin_turn(app, 0) != runtime.turn_build():
        return 3
    var window: scene.WindowRuntime = app.window
    let nodes: Int = view(state, window)
    app.window = window
    let built: Int = runtime.end_build(app, nodes)
    if built != scene.error_ok():
        return 10 + built
    out[0] = runtime.gpu_backend(app)
    var box: []i32 = core.make_i32(4)
    if runtime.node_box(app, morph.ui_key(5), box) != scene.error_ok():
        return 4
    let kind: Int = scene.event_kind_pointer_down()
    if runtime.inject_pointer(app, kind, box[0] + 64 * 8, box[1] + 64 * 8) != scene.error_ok():
        return 5
    if runtime.begin_turn(app, 0) != runtime.turn_events():
        return 6
    while runtime.next_event(app):
        let event: runtime.AppEvent = runtime.current_event(app)
        if event.action == 1 && runtime.event_activates(event):
            let _applied: Int = runtime.apply(app, update(state, Action.press))
    if runtime.end_events(app) != scene.error_ok() || state.clicks != 1:
        return 7
    if runtime.begin_turn(app, 0) != runtime.turn_build():
        return 8
    var window2: scene.WindowRuntime = app.window
    let nodes2: Int = view(state, window2)
    app.window = window2
    let rebuilt: Int = runtime.end_build(app, nodes2)
    if rebuilt != scene.error_ok():
        return 30 + rebuilt
    out[1] = runtime.gpu_backend(app)
    out[2] = 0
    if runtime.gpu_ready(app):
        out[2] = 1
    out[3] = runtime.gpu_diagnostic(app)
    return 0

// Reports whether both headless buffers hold the same frame.
func pixels_match(cpu_app: borrow runtime.App, gpu_app: borrow runtime.App) -> Bool:
    var y: Int = 0
    while y < 240:
        var x: Int = 0
        while x < 320:
            var channel: Int = 0
            while channel < 4:
                let expected: Int = runtime.headless_channel(cpu_app, x, y, channel)
                if runtime.headless_channel(gpu_app, x, y, channel) != expected:
                    return false
                channel = channel + 1
            x = x + 1
        y = y + 1
    return true

// Compares both applications and classifies the GPU run. The caller closes
// both applications afterwards so a created device never outlives main. A host
// without a usable device renders both frames on the CPU and must match the
// CPU-mode frames pixel for pixel. A host that presents through Vulkan reports
// the backend, the held device and a clean diagnostic, and presents the same
// pixels the CPU renderer produces.
func verdict(
    cpu_app: borrow runtime.App,
    gpu_app: borrow runtime.App,
    gpu_out: borrow []i32
) -> Int:
    if gpu_out[0] == runtime.backend_vulkan() && gpu_out[1] == runtime.backend_vulkan():
        if gpu_out[2] != 1 || gpu_out[3] != 0:
            return 47
        if !pixels_match(cpu_app, gpu_app):
            return 251
        return 42
    if gpu_out[0] != runtime.backend_cpu() || gpu_out[1] != runtime.backend_cpu():
        return 44
    if gpu_out[3] == 0:
        return 45
    if !pixels_match(cpu_app, gpu_app):
        return 250
    return 43

func main() -> Int
uses alloc, capability, mem, surface:
    var cpu_app: runtime.App = runtime.app_init()
    var cpu_pixels: []u8 = core.make_u8(320 * 240 * 4)
    var cpu_out: []i32 = core.make_i32(1024)
    var gpu_app: runtime.App = runtime.app_init()
    var gpu_pixels: []u8 = core.make_u8(320 * 240 * 4)
    var gpu_out: []i32 = core.make_i32(1024)
    var result: Int = 0
    let cpu_status: Int = drive(cpu_app, cpu_pixels, runtime.gpu_mode_cpu(), cpu_out)
    if cpu_status != 0:
        result = 100 + cpu_status
    else if cpu_out[0] != runtime.backend_cpu() || cpu_out[1] != runtime.backend_cpu():
        result = 150
    else:
        let gpu_status: Int = drive(gpu_app, gpu_pixels, runtime.gpu_mode_prefer(), gpu_out)
        if gpu_status != 0:
            result = 200 + gpu_status
        else:
            result = verdict(cpu_app, gpu_app, gpu_out.borrow())
    let cpu_closed: Int = runtime.close(cpu_app)
    let gpu_closed: Int = runtime.close(gpu_app)
    if cpu_closed != scene.error_ok() || gpu_closed != scene.error_ok():
        return 60
    return result
`
	stdout, code := buildAndRunSurfaceSceneOnArena(t, src)
	switch code {
	case 42:
		t.Log("preferred Vulkan device presented both headless frames and held the device")
	case 43:
		t.Log("no usable Vulkan device on this host; the preferred mode fell back to the CPU")
	case 251:
		t.Fatalf("Vulkan presenter frame differs from the CPU frame: stdout=%q exit=%d", stdout, code)
	default:
		t.Fatalf("Surface runtime GPU preference mismatch: stdout=%q exit=%d", stdout, code)
	}
}
