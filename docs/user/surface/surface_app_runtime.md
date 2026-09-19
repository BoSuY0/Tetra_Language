# Tetra Surface Application Runtime

Status: current for the Surface 2 linux-x64 real-window, wasm32-web browser-canvas and headless
targets. The runtime and the Morph builder are pure Tetra libraries over the canonical scene,
layout, text and CPU rendering pipeline; nothing here is a wrapper over a browser engine or a
platform widget toolkit.

`lib.core.surface_runtime` turns a static `init/update/view` module into a complete desktop
application: it owns the window, the scene arena, the layout cache, the text frame, the display
list, the damage plan and the event routing. `lib.core.morph` adds the declarative `ui_*` builder
that drafts a Morph recipe tree from plain function calls. The showcase in
`examples/surface/app/showcase.tetra` and the `tetra new surface-app` templates use both.

## Application Shape

```tetra
import lib.core.scene as scene
import lib.core.morph as morph
import lib.core.surface_runtime as runtime

struct State:
    count: Int
    revision: Int

enum Action:
    case increment

func init() -> State:
    return State(count: 0, revision: 0)

func update(state: inout State, action: Action) -> scene.UpdateResult:
    state.count = state.count + 1
    state.revision = state.revision + 1
    return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
```

The view is one function that receives the window runtime and a Morph builder context and
returns the committed node count:

```tetra
func view_with(
    window: inout scene.WindowRuntime,
    ui: inout morph.Ui,
    state: borrow State
) -> Int
uses mem:
    if !morph.ui_begin(window, ui, morph.ui_key(1)):
        return 0
    let bar: morph.UiBox = morph.ui_box_pad(morph.ui_box_height(morph.px(56)), morph.px(20), 0)
    if !morph.ui_toolbar(window, ui, morph.ui_key(2), bar):
        return 0
    let tool: morph.UiBox = morph.ui_box_self_center(morph.ui_box_auto())
    let _brand: scene.NodeRef = morph.ui_heading(window, ui, morph.ui_key(3), "Notes", tool)
    let _flex: scene.NodeRef = morph.ui_spacer(window, ui, morph.ui_key(4), morph.ui_box_grow(1))
    let _save: scene.NodeRef = morph.ui_button_primary(window, ui, morph.ui_key(5), "Save", 1, tool)
    if morph.ui_pop(ui) != scene.error_ok():
        return 0
    return morph.ui_end(window, ui)
```

## Morph Builder

The builder keeps a parent stack. Containers push themselves and return `Bool`; `ui_pop` closes
the current container. Leaves return a `scene.NodeRef`.

| Call | Recipe | Notes |
| --- | --- | --- |
| `ui_column`, `ui_row` | flow containers | `ui_box_gap` sets the child spacing |
| `ui_toolbar`, `ui_rail`, `ui_status` | window chrome | fixed height or width boxes |
| `ui_panel`, `ui_card`, `ui_list`, `ui_menu`, `ui_dialog` | surfaces | pad with `ui_box_pad` |
| `ui_heading`, `ui_label`, `ui_caption`, `ui_badge` | text | `ui_box_text` sizes to the run |
| `ui_button`, `ui_button_primary`, `ui_button_ghost` | actions | the action id reaches `update` |
| `ui_textbox` | editable text | pair with `text.TextModel` and `runtime.editor_apply` |
| `ui_progress`, `ui_divider`, `ui_spacer`, `ui_toast` | feedback | |

`UiBox` describes the layout constraint of one node. `ui_box_fill` stretches, `ui_box_grow(n)`
takes free space by weight, `ui_box_auto` sizes to content and `ui_box_fixed` pins both axes.
Flow overflow shrinks only growing and fill boxes, so exact toolbars and rails never collapse.

`ui_init` takes the theme, contrast and density ids from the Tetra Precision token table.
`ui_set_interaction(ui, runtime.interaction(app))` feeds hover, press and focus state into the
recipes so every control resolves its visual state through the token stages.

## Runtime Turns

The runtime is pull based. One turn either builds a frame or delivers one event batch:

```tetra
func step(timeout_ms: Int) -> Int
uses alloc, capability, mem, surface:
    var app: runtime.App = program.app
    var state: State = program.state
    let turn: Int = runtime.begin_turn(app, timeout_ms)
    var status: Int = turn
    if turn == runtime.turn_build():
        var ui: morph.Ui = ui_for(state, runtime.interaction(app), program.storage)
        status = runtime.end_build(app, view_with(app.window, ui, state))
    else if turn == runtime.turn_events():
        while runtime.next_event(app) && status >= 0:
            let event: runtime.AppEvent = runtime.current_event(app)
            if runtime.event_activates(event) && event.action == 1:
                status = runtime.apply(app, update(state, Action.increment))
        status = runtime.end_events(app)
    program.app = app
    program.state = state
    return status
```

`begin_turn` returns `turn_build`, `turn_events`, `turn_idle` or `turn_quit`. `end_build` runs
layout, text shaping, display-list build, damage planning and CPU rendering, then presents the
frame. `apply` records the `UpdateResult` so the next turn rebuilds when the revision changed.

## Targets

- **linux-x64:** `runtime.open(app, title, width, height)` creates a Wayland window through the
  Surface Host ABI v2 and `step(-1)` blocks until the next event.
- **wasm32-web:** the same module exports `tetra_surface_web_step`,
  `tetra_surface_web_animation_active` and `tetra_surface_web_profile`; the compiler-owned page
  calls them once per animation frame. `runtime.is_cooperative(app)` is true, so `main` returns
  after opening.
- **headless:** `runtime.open_headless(app, pixels, width, height)` renders into an RGBA buffer.
  `headless_channel`, `node_box` and `inject_pointer` drive tests without a display. The
  templates run this path from `main` when `runtime.open` fails, so `tetra run` exits 0 in CI.

## GPU Presentation

The runtime presents through the CPU renderer or through the Vulkan presenter. Three modes
select the policy:

- `runtime.gpu_mode_auto()` is the default. Animated frames with a measured Vulkan benefit
  promote to the device and static frames release it.
- `runtime.gpu_mode_prefer()` probes Vulkan on the first damaged frame, verifies that frame
  pixel-for-pixel against the CPU renderer and then keeps the device for every frame.
- `runtime.gpu_mode_cpu()` never creates a device.

Call `runtime.set_gpu_mode(app, runtime.gpu_mode_prefer())` before `runtime.open` so the first
frame runs the probe. A host without a usable device, a failed probe or a device that fails
mid-frame falls back to the CPU renderer once; `runtime.gpu_diagnostic(app)` reports the
status. `runtime.gpu_backend(app)` names the backend that presented the last frame
(`backend_cpu()` or `backend_vulkan()`), `runtime.gpu_ready(app)` is true while the device is
held for the next frame, and profile word 7 carries the same backend value. The templates and
the showcase prefer the GPU and show the backend in the status bar. The headless target
renders through the same device into the pixel buffer, so tests compare both backends.

The prefer mode also snaps paint geometry to whole device pixels when the display list is
built: box edges, corner radii, border widths, clips and shadow metrics round to the nearest
pixel while layout and hit testing keep their 26.6 precision. The Vulkan renderer rasterizes
whole-pixel geometry only, so snapping lets it accept every command a flow layout produces.
A frame that never reaches a device is pixel-identical to the same frame in CPU mode. A frame
that a device presents is not yet: the device drops the ascender rows of every glyph run, so
text renders shorter than the CPU renderer draws it. Auto and CPU modes keep the sub-pixel
display list.

## Capacity

`surface_runtime.node_capacity()` is 1024 nodes per committed scene; every runtime buffer is
sized from it. `morph.ui_error(ui)` reports `scene.error_capacity()` when a view exceeds the
arena and `end_build` fails with the layout or text status, so a view never renders partially.

## Evidence

- `compiler/tests/semantics/surface_runtime_test.go` builds the Morph tree, checks the resolved
  layout boxes, renders headless, injects a press and confirms the reducer observed it.
- `compiler/tests/semantics/surface_runtime_gpu_test.go` renders the same two frames in CPU
  mode and in preferred GPU mode. A host without a usable device must fall back and match the
  CPU frames pixel for pixel; a host with a Vulkan device must report `backend_vulkan()` for
  both frames, hold the device and keep a clean diagnostic. Pixel parity on a device waits on
  the glyph ascender defect above.
- `cli/cmd/tetra/tetra_suite_test.go` generates every `tetra new surface-app` template, checks,
  builds and runs it without a display.
- `examples/surface/app/showcase.tetra` is the full desktop showcase with themes, density, a
  navigation rail, metric panels, an editable notes model and a status bar.
