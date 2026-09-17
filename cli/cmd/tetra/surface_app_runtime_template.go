package main

import "strings"

// surfaceAppRuntimeSourceV2 renders the windowed Surface 2 project templates.
// Every kind shares one application skeleton: static init/update/view, the
// Morph declarative builder for the view tree and the Surface runtime for the
// window, the event loop, the wasm32-web cooperative entry points and the
// headless self-check that `tetra run` executes when no display exists.
func surfaceAppRuntimeSourceV2(spec surfaceAppTemplateSpec) string {
	title := "Minimal"
	pages := surfaceAppMinimalPagesV2
	content := surfaceAppMinimalContentV2
	switch spec.Kind {
	case "dashboard":
		title = "Dashboard"
		pages = surfaceAppDashboardPagesV2
		content = surfaceAppDashboardContentV2
	case "settings":
		title = "Settings"
		pages = surfaceAppSettingsPagesV2
		content = surfaceAppSettingsContentV2
	}
	replacer := strings.NewReplacer(
		"@@KIND@@", spec.Kind,
		"@@TITLE@@", title,
		"@@PAGES@@", pages,
		"@@CONTENT@@", content,
	)
	return replacer.Replace(surfaceAppRuntimeSkeletonV2)
}

const surfaceAppRuntimeSkeletonV2 = `// Surface 2 @@KIND@@ template: a window application built with
// the static init/update/view convention, the Morph declarative builder and
// the Surface runtime. The same source opens a native window, runs cooperatively
// on wasm32-web and verifies itself headless when no display is available.
module main

import lib.core.scene as scene
import lib.core.morph as morph
import lib.core.surface_runtime as runtime

struct State:
    page: Int
    count: Int
    theme: Int
    revision: Int
    // 1 while the runtime presented the last frame through Vulkan.
    backend: Int

enum Action:
    case select_page(Int)
    case increment
    case cycle_theme

// Preallocated storage for the Morph builder, owned by the entry module.
struct UiStorage:
    token_words: []i32
    layout_words: []i32
    parent_slots: []i32
    parent_epochs: []i32

struct Program:
    app: runtime.App
    state: State
    storage: UiStorage

var program: Program

func action_theme() -> Int:
    return 10

func action_increment() -> Int:
    return 11

func action_page_base() -> Int:
    return 20

// Key of the primary action; the headless self-check presses it.
func primary_action_key() -> scene.Key:
    return morph.ui_key(53)

@@PAGES@@

func theme_text(theme: Int) -> String:
    if theme == 1:
        return "Graphite"
    if theme == 2:
        return "High contrast"
    return "Light"

func backend_text(backend: Int) -> String:
    if backend == 1:
        return "Vulkan renderer"
    return "CPU renderer"

func count_text(value: Int) -> String:
    if value <= 0:
        return "0"
    if value == 1:
        return "1"
    if value == 2:
        return "2"
    if value == 3:
        return "3"
    if value == 4:
        return "4"
    if value == 5:
        return "5"
    return "6 or more"

func init() -> State:
    return State(page: 0, count: 0, theme: 0, revision: 0, backend: 0)

func changed(state: inout State) -> scene.UpdateResult:
    state.revision = state.revision + 1
    return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)

func update(state: inout State, action: Action) -> scene.UpdateResult:
    match action:
        case Action.select_page(page):
            if page < 0 || page >= page_count():
                return scene.update_result(0, 0, 0, 0, false, scene.error_invalid(), 0, 0)
            state.page = page
            return changed(state)
        case Action.increment:
            state.count = state.count + 1
            return changed(state)
        case Action.cycle_theme:
            state.theme = (state.theme + 1) % 3
            return changed(state)
    return scene.update_result(0, 0, 0, 0, false, scene.error_invalid(), 0, 0)

// Builds the Morph context for one frame from the current state.
func ui_for(
    state: borrow State,
    interaction: morph.UiInteraction,
    storage: UiStorage
) -> morph.Ui
uses mem:
    var theme: Int = morph.theme_light_id()
    var contrast: Int = morph.contrast_standard_id()
    if state.theme == 1:
        theme = morph.theme_graphite_id()
    else if state.theme == 2:
        contrast = morph.contrast_high_id()
    let tokens: morph.TokenTable = morph.precision_token_table(storage.token_words)
    var ui: morph.Ui = morph.ui_init(
        tokens,
        storage.layout_words,
        storage.parent_slots,
        storage.parent_epochs,
        theme,
        contrast,
        morph.density_normal_id(),
        65536
    )
    let _interaction: Int = morph.ui_set_interaction(ui, interaction)
    return ui

func view_nav(
    window: inout scene.WindowRuntime,
    ui: inout morph.Ui,
    state: borrow State
) -> Bool
uses mem:
    let rail_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_pad(morph.ui_box_width(morph.px(200)), morph.px(12), morph.px(16)),
        morph.px(4)
    )
    if !morph.ui_rail(window, ui, morph.ui_key(20), rail_box):
        return false
    let caption_box: morph.UiBox = morph.ui_box_pad(morph.ui_box_text(), morph.px(12), 0)
    let _section: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(21),
        "PAGES",
        caption_box
    )
    var page: Int = 0
    while page < page_count():
        let _item: scene.NodeRef = morph.ui_button_ghost(
            window,
            ui,
            morph.ui_key_at(22, page),
            page_title(page),
            action_page_base() + page,
            state.page == page,
            morph.ui_box_text()
        )
        page = page + 1
    return morph.ui_pop(ui) == scene.error_ok()

@@CONTENT@@

// Drafts the complete window: toolbar, navigation rail, content and status.
func view_with(
    window: inout scene.WindowRuntime,
    ui: inout morph.Ui,
    state: borrow State
) -> Int
uses mem:
    if !morph.ui_begin(window, ui, morph.ui_key(1)):
        return 0
    let toolbar_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_pad(morph.ui_box_height(morph.px(56)), morph.px(20), morph.px(10)),
        morph.px(8)
    )
    if !morph.ui_toolbar(window, ui, morph.ui_key(2), toolbar_box):
        return 0
    let tool: morph.UiBox = morph.ui_box_self_center(morph.ui_box_auto())
    let _brand: scene.NodeRef = morph.ui_heading(window, ui, morph.ui_key(3), "@@TITLE@@", tool)
    let _flex: scene.NodeRef = morph.ui_spacer(window, ui, morph.ui_key(4), morph.ui_box_grow(1))
    let _theme: scene.NodeRef = morph.ui_button_ghost(
        window,
        ui,
        morph.ui_key(5),
        "Theme",
        action_theme(),
        false,
        tool
    )
    if morph.ui_pop(ui) != scene.error_ok():
        return 0
    if !morph.ui_row(window, ui, morph.ui_key(10), morph.ui_box_grow(1)):
        return 0
    if !view_nav(window, ui, state):
        return 0
    if !view_content(window, ui, state):
        return 0
    if morph.ui_pop(ui) != scene.error_ok():
        return 0
    let status_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_pad(morph.ui_box_height(morph.px(32)), morph.px(20), morph.px(6)),
        morph.px(16)
    )
    if !morph.ui_status(window, ui, morph.ui_key(90), status_box):
        return 0
    let _ready: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(91),
        "Ready",
        morph.ui_box_auto()
    )
    let _theme_name: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(92),
        theme_text(state.theme),
        morph.ui_box_auto()
    )
    let _backend: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(93),
        backend_text(state.backend),
        morph.ui_box_auto()
    )
    if morph.ui_pop(ui) != scene.error_ok():
        return 0
    return morph.ui_end(window, ui)

func view(state: borrow State, window: inout scene.WindowRuntime) -> Int
uses alloc, mem:
    var ui: morph.Ui = ui_for(state, morph.ui_interaction_none(), program.storage)
    return view_with(window, ui, state)

func dispatch(app: inout runtime.App, state: inout State, event: runtime.AppEvent) -> Int
uses alloc, mem:
    if !runtime.event_activates(event):
        return scene.error_ok()
    let action: Int = event.action
    if action == action_theme():
        return runtime.apply(app, update(state, Action.cycle_theme))
    if action == action_increment():
        return runtime.apply(app, update(state, Action.increment))
    let page_base: Int = action_page_base()
    if action >= page_base && action < page_base + page_count():
        let selected: Action = Action.select_page(action - page_base)
        return runtime.apply(app, update(state, selected))
    return scene.error_ok()

// One runtime turn: build a frame or route one event batch.
func backend_flag(app: borrow runtime.App) -> Int:
    if runtime.gpu_backend(app) == runtime.backend_vulkan():
        return 1
    return 0

func step(timeout_ms: Int) -> Int
uses alloc, capability, mem, surface:
    var app: runtime.App = program.app
    var state: State = program.state
    let turn: Int = runtime.begin_turn(app, timeout_ms)
    var status: Int = turn
    if turn == runtime.turn_build():
        state.backend = backend_flag(app)
        var ui: morph.Ui = ui_for(state, runtime.interaction(app), program.storage)
        let nodes: Int = view_with(app.window, ui, state)
        status = runtime.end_build(app, nodes)
        // The status bar names the backend that presented the frame, so a
        // backend change repaints once.
        if status == scene.error_ok() && backend_flag(app) != state.backend:
            status = runtime.request_repaint(app)
        if status != scene.error_ok():
            status = -status
    else if turn == runtime.turn_events():
        var routed: Bool = runtime.next_event(app)
        while routed && status >= 0:
            let event: runtime.AppEvent = runtime.current_event(app)
            let dispatched: Int = dispatch(app, state, event)
            if dispatched != scene.error_ok():
                status = -dispatched
            routed = runtime.next_event(app)
        if status >= 0:
            status = runtime.end_events(app)
            if status != scene.error_ok():
                status = -status
    program.app = app
    program.state = state
    return status

@export("tetra_surface_web_step")
func web_step() -> Int
uses alloc, capability, mem, surface:
    let status: Int = step(0)
    if status == runtime.turn_quit() || status < 0:
        var app: runtime.App = program.app
        let _closed: Int = runtime.close(app)
        program.app = app
        return 1
    return 0

@export("tetra_surface_web_animation_active")
func web_animation_active() -> Int:
    if runtime.animation_active(program.app):
        return 1
    return 0

@export("tetra_surface_web_profile")
func web_profile(index: Int) -> Int:
    return runtime.profile_word(program.app, index)

// Headless self-check used when no display is available: build one frame,
// press the primary action and confirm the reducer observed it.
func self_check() -> Int
uses alloc, capability, mem, surface:
    var app: runtime.App = runtime.app_init()
    var pixels: []u8 = core.make_u8(960 * 640 * 4)
    let opened: Int = runtime.open_headless(app, pixels, 960, 640)
    if opened != scene.error_ok():
        return opened
    program.app = app
    if step(0) != scene.error_ok():
        return 1
    var box: []i32 = core.make_i32(4)
    var running: runtime.App = program.app
    if runtime.node_box(running, primary_action_key(), box) != scene.error_ok():
        return 2
    let kind: Int = scene.event_kind_pointer_down()
    let injected: Int = runtime.inject_pointer(running, kind, box[0] + 64 * 8, box[1] + 64 * 8)
    program.app = running
    if injected != scene.error_ok():
        return 3
    if step(0) != scene.error_ok():
        return 4
    if program.state.count != 1:
        return 5
    running = program.app
    let closed: Int = runtime.close(running)
    program.app = running
    return closed

func main() -> Int
uses alloc, capability, mem, surface:
    var app: runtime.App = runtime.app_init()
    // Present through Vulkan when the host has a device; otherwise the CPU.
    let _mode: Int = runtime.set_gpu_mode(app, runtime.gpu_mode_prefer())
    var state: State = init()
    var token_words: []i32 = core.make_i32(morph.precision_token_word_count())
    var layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var parent_slots: []i32 = core.make_i32(morph.ui_stack_capacity())
    var parent_epochs: []i32 = core.make_i32(morph.ui_stack_capacity())
    var storage: UiStorage = UiStorage(
        token_words: token_words,
        layout_words: layout_words,
        parent_slots: parent_slots,
        parent_epochs: parent_epochs,
    )
    var local: Program = Program(app: app, state: state, storage: storage)
    program = local
    var opening: runtime.App = program.app
    let opened: Int = runtime.open(opening, "@@TITLE@@", 960, 640)
    program.app = opening
    if opened != scene.error_ok():
        return self_check()
    if runtime.is_cooperative(program.app):
        return 0
    var status: Int = 0
    while status >= 0 && status != runtime.turn_quit():
        status = step(-1)
    var running: runtime.App = program.app
    let closed: Int = runtime.close(running)
    program.app = running
    if status < 0:
        return -status
    return closed
`

const surfaceAppMinimalPagesV2 = `func page_count() -> Int:
    return 3

func page_title(page: Int) -> String:
    if page == 1:
        return "Activity"
    if page == 2:
        return "Settings"
    return "Home"

func page_caption(page: Int, backend: Int) -> String:
    if page == 1:
        return "Every action flows through the static reducer"
    if page == 2:
        return "Theme and density come from the Tetra Precision tokens"
    if backend == 1:
        return "Rendered by the Vulkan presenter, verified against the CPU renderer"
    return "Rendered by the canonical Surface CPU pipeline"`

const surfaceAppMinimalContentV2 = `func view_content(
    window: inout scene.WindowRuntime,
    ui: inout morph.Ui,
    state: borrow State
) -> Bool
uses mem:
    let content_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_pad(morph.ui_box_grow(1), morph.px(28), morph.px(24)),
        morph.px(16)
    )
    if !morph.ui_column(window, ui, morph.ui_key(40), content_box):
        return false
    let _title: scene.NodeRef = morph.ui_heading(
        window,
        ui,
        morph.ui_key(41),
        page_title(state.page),
        morph.ui_box_text()
    )
    let _caption: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(42),
        page_caption(state.page, state.backend),
        morph.ui_box_text()
    )
    let panel_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_pad(morph.ui_box_height(morph.px(148)), morph.px(20), morph.px(18)),
        morph.px(10)
    )
    if !morph.ui_card(window, ui, morph.ui_key(50), panel_box):
        return false
    let _label: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(51),
        "ACTIVATIONS",
        morph.ui_box_text()
    )
    let _count: scene.NodeRef = morph.ui_heading(
        window,
        ui,
        morph.ui_key(52),
        count_text(state.count),
        morph.ui_box_text()
    )
    if !morph.ui_row(window, ui, morph.ui_key(54), morph.ui_box_height(morph.px(36))):
        return false
    let _action: scene.NodeRef = morph.ui_button_primary(
        window,
        ui,
        primary_action_key(),
        "Activate",
        action_increment(),
        morph.ui_box_auto()
    )
    if morph.ui_pop(ui) != scene.error_ok():
        return false
    if morph.ui_pop(ui) != scene.error_ok():
        return false
    return morph.ui_pop(ui) == scene.error_ok()`

const surfaceAppDashboardPagesV2 = `func page_count() -> Int:
    return 4

func page_title(page: Int) -> String:
    if page == 1:
        return "Builds"
    if page == 2:
        return "Deploys"
    if page == 3:
        return "Team"
    return "Overview"

func page_caption(page: Int) -> String:
    if page == 1:
        return "Build history for every capsule and target"
    if page == 2:
        return "Rollouts across linux-x64 and wasm32-web"
    if page == 3:
        return "Who is on call and what they own"
    return "Live metrics rendered by the canonical Surface pipeline"`

const surfaceAppDashboardContentV2 = `func view_metric(
    window: inout scene.WindowRuntime,
    ui: inout morph.Ui,
    key_base: Int,
    title: borrow String,
    value: borrow String,
    note: borrow String,
    progress_per_mille: Int
) -> Bool
uses mem:
    let panel_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_pad(morph.ui_box_grow(1), morph.px(20), morph.px(18)),
        morph.px(8)
    )
    if !morph.ui_card(window, ui, morph.ui_key(key_base), panel_box):
        return false
    let _title: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(key_base + 1),
        title,
        morph.ui_box_text()
    )
    let _value: scene.NodeRef = morph.ui_heading(
        window,
        ui,
        morph.ui_key(key_base + 2),
        value,
        morph.ui_box_text()
    )
    let _note: scene.NodeRef = morph.ui_label(
        window,
        ui,
        morph.ui_key(key_base + 3),
        note,
        morph.ui_box_text()
    )
    let _space: scene.NodeRef = morph.ui_spacer(
        window,
        ui,
        morph.ui_key(key_base + 4),
        morph.ui_box_grow(1)
    )
    let bar_key: scene.Key = morph.ui_key(key_base + 5)
    if !morph.ui_progress(window, ui, bar_key, progress_per_mille, morph.ui_box_text()):
        return false
    return morph.ui_pop(ui) == scene.error_ok()

func view_content(
    window: inout scene.WindowRuntime,
    ui: inout morph.Ui,
    state: borrow State
) -> Bool
uses mem:
    let content_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_pad(morph.ui_box_grow(1), morph.px(28), morph.px(24)),
        morph.px(16)
    )
    if !morph.ui_column(window, ui, morph.ui_key(40), content_box):
        return false
    let _title: scene.NodeRef = morph.ui_heading(
        window,
        ui,
        morph.ui_key(41),
        page_title(state.page),
        morph.ui_box_text()
    )
    let _caption: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(42),
        page_caption(state.page),
        morph.ui_box_text()
    )
    let metrics_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_height(morph.px(168)),
        morph.px(16)
    )
    if !morph.ui_row(window, ui, morph.ui_key(43), metrics_box):
        return false
    if !view_metric(window, ui, 60, "BUILDS", "428", "+12 this week", 720):
        return false
    if !view_metric(window, ui, 70, "TESTS PASSING", "94%", "3 flaky, 0 failing", 940):
        return false
    if !view_metric(window, ui, 80, "DEPLOYS", "2 min ago", "linux-x64 · wasm32-web", 1000):
        return false
    if morph.ui_pop(ui) != scene.error_ok():
        return false
    let panel_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_pad(morph.ui_box_height(morph.px(96)), morph.px(20), morph.px(18)),
        morph.px(10)
    )
    if !morph.ui_card(window, ui, morph.ui_key(50), panel_box):
        return false
    let _label: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(51),
        "MANUAL ROLLOUTS",
        morph.ui_box_text()
    )
    let action_row: morph.UiBox = morph.ui_box_gap(morph.ui_box_height(morph.px(36)), morph.px(16))
    if !morph.ui_row(window, ui, morph.ui_key(54), action_row):
        return false
    let _action: scene.NodeRef = morph.ui_button_primary(
        window,
        ui,
        primary_action_key(),
        "Roll out",
        action_increment(),
        morph.ui_box_auto()
    )
    let count_box: morph.UiBox = morph.ui_box_self_center(morph.ui_box_auto())
    let _count: scene.NodeRef = morph.ui_label(
        window,
        ui,
        morph.ui_key(52),
        count_text(state.count),
        count_box
    )
    if morph.ui_pop(ui) != scene.error_ok():
        return false
    if morph.ui_pop(ui) != scene.error_ok():
        return false
    return morph.ui_pop(ui) == scene.error_ok()`

const surfaceAppSettingsPagesV2 = `func page_count() -> Int:
    return 3

func page_title(page: Int) -> String:
    if page == 1:
        return "Editor"
    if page == 2:
        return "Shortcuts"
    return "Appearance"

func page_caption(page: Int) -> String:
    if page == 1:
        return "Tab size, wrapping and the Unicode text core"
    if page == 2:
        return "Every binding routes through the static reducer"
    return "Theme, contrast and density from the Tetra Precision tokens"`

const surfaceAppSettingsContentV2 = `func view_setting(
    window: inout scene.WindowRuntime,
    ui: inout morph.Ui,
    key_base: Int,
    title: borrow String,
    value: borrow String
) -> Bool
uses mem:
    let row_box: morph.UiBox = morph.ui_box_space_between(morph.ui_box_height(morph.px(40)))
    if !morph.ui_row(window, ui, morph.ui_key(key_base), row_box):
        return false
    let cell: morph.UiBox = morph.ui_box_self_center(morph.ui_box_auto())
    let _title: scene.NodeRef = morph.ui_label(window, ui, morph.ui_key(key_base + 1), title, cell)
    let _value: scene.NodeRef = morph.ui_badge(window, ui, morph.ui_key(key_base + 2), value, cell)
    return morph.ui_pop(ui) == scene.error_ok()

func view_content(
    window: inout scene.WindowRuntime,
    ui: inout morph.Ui,
    state: borrow State
) -> Bool
uses mem:
    let content_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_pad(morph.ui_box_grow(1), morph.px(28), morph.px(24)),
        morph.px(16)
    )
    if !morph.ui_column(window, ui, morph.ui_key(40), content_box):
        return false
    let _title: scene.NodeRef = morph.ui_heading(
        window,
        ui,
        morph.ui_key(41),
        page_title(state.page),
        morph.ui_box_text()
    )
    let _caption: scene.NodeRef = morph.ui_caption(
        window,
        ui,
        morph.ui_key(42),
        page_caption(state.page),
        morph.ui_box_text()
    )
    let panel_box: morph.UiBox = morph.ui_box_gap(
        morph.ui_box_pad(morph.ui_box_height(morph.px(232)), morph.px(20), morph.px(12)),
        morph.px(4)
    )
    if !morph.ui_card(window, ui, morph.ui_key(50), panel_box):
        return false
    if !view_setting(window, ui, 60, "Theme", theme_text(state.theme)):
        return false
    let _first: scene.NodeRef = morph.ui_divider(window, ui, morph.ui_key(63))
    if !view_setting(window, ui, 64, "Density", "Normal"):
        return false
    let _second: scene.NodeRef = morph.ui_divider(window, ui, morph.ui_key(67))
    if !view_setting(window, ui, 68, "Applied changes", count_text(state.count)):
        return false
    let action_row: morph.UiBox = morph.ui_box_gap(morph.ui_box_height(morph.px(44)), morph.px(12))
    if !morph.ui_row(window, ui, morph.ui_key(54), action_row):
        return false
    let cell: morph.UiBox = morph.ui_box_self_end(morph.ui_box_auto())
    let _action: scene.NodeRef = morph.ui_button_primary(
        window,
        ui,
        primary_action_key(),
        "Apply",
        action_increment(),
        cell
    )
    let _cycle: scene.NodeRef = morph.ui_button_ghost(
        window,
        ui,
        morph.ui_key(55),
        "Next theme",
        action_theme(),
        false,
        cell
    )
    if morph.ui_pop(ui) != scene.error_ok():
        return false
    if morph.ui_pop(ui) != scene.error_ok():
        return false
    return morph.ui_pop(ui) == scene.error_ok()`
