package compiler_test

import "testing"

// The Morph declarative builder resolves boxes into canonical layout
// constraints and paints through the same recipe table as hand-drafted scenes.
func TestSurfaceMorphBuilderResolvesFlowLayout(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.morph as morph

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(65536)
    var bytes: []u8 = core.make_u8(4096)
    var window: scene.WindowRuntime = scene.window_init(words, bytes, 1)
    let metrics: Int = scene.window_set_metrics(window, 640 * 64, 480 * 64, 64, 65536)
    if metrics != scene.error_ok():
        return 1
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
    if !morph.ui_valid(ui):
        return 2
    if !morph.ui_begin(window, ui, morph.ui_key(1)):
        return 3
    let bar: morph.UiBox = morph.ui_box_pad(morph.ui_box_height(morph.px(56)), morph.px(16), 0)
    if !morph.ui_toolbar(window, ui, morph.ui_key(2), bar):
        return 4
    let brand: scene.NodeRef = morph.ui_heading(
        window,
        ui,
        morph.ui_key(3),
        "Tetra",
        morph.ui_box_auto()
    )
    let flex: scene.NodeRef = morph.ui_spacer(window, ui, morph.ui_key(4), morph.ui_box_grow(1))
    let action: scene.NodeRef = morph.ui_button_primary(
        window,
        ui,
        morph.ui_key(5),
        "Save",
        7,
        morph.ui_box_auto()
    )
    if morph.ui_pop(ui) != scene.error_ok():
        return 5
    if !morph.ui_row(window, ui, morph.ui_key(6), morph.ui_box_grow(1)):
        return 6
    if !morph.ui_rail(window, ui, morph.ui_key(7), morph.ui_box_width(morph.px(200))):
        return 7
    if morph.ui_pop(ui) != scene.error_ok():
        return 8
    if !morph.ui_card(window, ui, morph.ui_key(8), morph.ui_box_grow(1)):
        return 9
    if !morph.ui_progress(window, ui, morph.ui_key(9), 250, morph.ui_box_text()):
        return 10
    if morph.ui_pop(ui) != scene.error_ok() || morph.ui_pop(ui) != scene.error_ok():
        return 11
    let count: Int = morph.ui_end(window, ui)
    if morph.ui_error(ui) != scene.error_ok():
        return 12
    if count < 9:
        return 60 + count
    let resolved: scene.ResolvedScene = scene.resolved_scene(window.scene)
    var entries: []i32 = core.make_i32(20 * 32)
    var index: []i32 = core.make_i32(80)
    var dirty: []i32 = core.make_i32(40)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, index, dirty)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, window.scene, resolved) != scene.error_ok():
        return 13
    let computed: Int = scene.layout_cache_compute(
        cache,
        window.scene,
        resolved,
        640 * 64,
        480 * 64,
        intrinsic
    )
    if computed != scene.error_ok():
        return 14
    let toolbar: scene.LayoutBox = scene.layout_box_at(
        cache,
        scene.layout_cache_find_index(cache, morph.ui_key(2))
    )
    let body: scene.LayoutBox = scene.layout_box_at(
        cache,
        scene.layout_cache_find_index(cache, morph.ui_key(6))
    )
    let rail: scene.LayoutBox = scene.layout_box_at(
        cache,
        scene.layout_cache_find_index(cache, morph.ui_key(7))
    )
    let card: scene.LayoutBox = scene.layout_box_at(
        cache,
        scene.layout_cache_find_index(cache, morph.ui_key(8))
    )
    let button: scene.LayoutBox = scene.layout_box_at(
        cache,
        scene.layout_cache_find_index(cache, morph.ui_key(5))
    )
    // The fixed toolbar never shrinks; the growing row absorbs the rest.
    if toolbar.height != 56 * 64 || toolbar.width != 640 * 64:
        return 15
    if body.y != 56 * 64 || body.height != 424 * 64:
        return 16
    if rail.width != 200 * 64 || card.x != 200 * 64 || card.width != 440 * 64:
        return 17
    // The primary action is pushed to the padded right edge by the spacer
    // and stays inside the toolbar band.
    if button.x + button.width != 624 * 64:
        return 18
    if button.height <= 0 || button.y < 0 || button.y + button.height > 56 * 64:
        return 20
    if scene.node_ref_is_none(brand) || scene.node_ref_is_none(flex):
        return 19
    if scene.node_ref_is_none(action):
        return 19
    return 42
`
	stdout, code := buildAndRunSurfaceScene(t, src)
	if code != 42 {
		t.Fatalf("Morph builder layout mismatch: stdout=%q exit=%d", stdout, code)
	}
}

// The Surface runtime drives a complete headless application turn: build a
// frame, inspect rendered pixels, inject a pointer press, route the action to
// the reducer and rebuild.
func TestSurfaceRuntimeHeadlessTurnRoutesActions(t *testing.T) {
	// Keep the exact pixel check apart from parallel tests in this process.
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
        "Ласкаво просимо",
        morph.ui_box_text()
    )
    let note: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(4),
        "Surface runtime smoke",
        morph.ui_box_text()
    )
    let button_box: morph.UiBox = morph.ui_box_fixed(morph.px(160), morph.px(36))
    let button: scene.NodeRef = morph.ui_button_primary(
        window,
        ui,
        morph.ui_key(5),
        "Натиснути",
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

func main() -> Int
uses alloc, capability, mem, surface:
    var app: runtime.App = runtime.app_init()
    var state: State = init()
    var pixels: []u8 = core.make_u8(400 * 300 * 4)
    let opened: Int = runtime.open_headless(app, pixels, 400, 300)
    if opened != scene.error_ok():
        return 100 + opened
    if !runtime.is_open(app) || !runtime.is_headless(app):
        return 101
    let first: Int = runtime.begin_turn(app, 0)
    if first != runtime.turn_build():
        return 110
    let nodes: Int = view(state, app.window)
    if nodes != 5:
        return 120
    let built: Int = runtime.end_build(app, nodes)
    if built != scene.error_ok():
        return 130 + built
    // Canvas is light (247,248,250); the button interior is accent blue.
    if runtime.headless_channel(app, 2, 2, 2) != 247:
        return 140
    var box: []i32 = core.make_i32(4)
    if runtime.node_box(app, morph.ui_key(5), box) != scene.error_ok():
        return 150
    // Use the right interior, clear of both rounded corners and the label.
    let bx: Int = (box[0] + box[2]) / 64 - 24
    let by: Int = (box[1] + box[3] / 2) / 64
    let red: Int = runtime.headless_channel(app, bx, by, 2)
    let blue: Int = runtime.headless_channel(app, bx, by, 0)
    if red != 64 || blue != 238:
        return 160
    if runtime.begin_turn(app, 0) != runtime.turn_idle():
        return 170
    let kind: Int = scene.event_kind_pointer_down()
    let down: Int = runtime.inject_pointer(app, kind, box[0] + 64 * 8, box[1] + 64 * 8)
    if down != scene.error_ok():
        return 180 + down
    let turn: Int = runtime.begin_turn(app, 0)
    if turn != runtime.turn_events():
        return 190 + turn
    var delivered: Int = 0
    while runtime.next_event(app):
        let event: runtime.AppEvent = runtime.current_event(app)
        if event.action == 1 && runtime.event_activates(event):
            delivered = delivered + 1
            let applied: Int = runtime.apply(app, update(state, Action.press))
    let ended: Int = runtime.end_events(app)
    if ended != scene.error_ok():
        return 200 + ended
    if delivered != 1 || state.clicks != 1:
        return 210
    let rebuild: Int = runtime.begin_turn(app, 0)
    if rebuild != runtime.turn_build():
        return 220 + rebuild
    let nodes2: Int = view(state, app.window)
    let built2: Int = runtime.end_build(app, nodes2)
    if built2 != scene.error_ok():
        return 230 + built2
    if runtime.frame_count(app) != 2:
        return 240
    if runtime.close(app) != scene.error_ok():
        return 250
    return 42
`
	stdout, code := buildAndRunSurfaceSceneOnArena(t, src)
	if code != 42 {
		t.Fatalf("Surface runtime headless turn mismatch: stdout=%q exit=%d", stdout, code)
	}
}
