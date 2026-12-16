# Tetra UI

Tetra UI is a userland Eco package for declarative views, interactive controls, and messenger
features. It depends on Tetra Surface. Use the layout, render graph, spatial index, and text
modules without opening a window. Use the engine host and `compositor` to paint a window.
Keep the two packages in their relative positions in a checkout.

## Frames and input

Start an `app.App<T>` with your model. When `app.needs_frame` is true, build a fresh
`widgets.Tree` from `state.read(app.model)`. Create leaves with constructors such as `Text`,
`Button`, and `TextInput`. Use their widget IDs as children of `VStack`, `HStack`, or `ZStack`.
`widgets.pair` makes a two-child slice.

Call `app.render` with that tree, its root, the target size, and the revision you read.
`app.paint_at` returns bounds, clipping, and any modal panel for each widget in paint order.
`app.render_plan` schedules the tree draw. The host supplies drawing, fonts, window input,
and accessibility bindings. Pass the same tree and frame to `app.click` or `app.edit`.
For a model with no owned allocations, apply the action with `state.set`. After presentation,
pass the frame to `app.presented`. A stale frame cannot clear a newer model revision.

If the model owns data such as a draft String, create it with `state.owned`. Assign the
result of `state.replacing` to the state variable after an edit. The new state owns the
replacement and carries the next revision for the frame.

## Conversations and motion

- `virtual_list` stores positive row heights, stable message IDs, and ascending date keys.
  It uses the engine's prefix index for logarithmic height updates and range lookup.
  Use `window` for the half-open overscan range and the active date header. `row_at` gives
  the message's content offset. The sticky header's `y` is relative to the viewport.
- To prepend a page, allocate `count(list) + item_count(older)` rows. Call `prepend` with that
  separate buffer. If it returns an offset, build the next snapshot with the same header height
  and scroll to that offset. A page rebuild takes linear time.
- `rich_text` parses emphasis, inline and fenced code, HTTP(S) URLs, links, and mentions.
  Spans use UTF-8 byte offsets into the displayed text. Use `wrap_with_metrics` for shaped
  grapheme advances, `drag` for selection, and `clipboard_text` for the host clipboard.
  `link_at_point` identifies a span under the pointer and `span_target` reads its target.
  The host handles activation.
  This is a Markdown subset.
- `motion` takes elapsed seconds. Use `retarget` to change a spring target without clearing
  its velocity. Use `rubber_band` while dragging, then `step_scroll` after release. Key a
  `Flip` by message or widget ID and apply `transform` to the final layout about its top-left
  corner. A host can skip the transition and paint the final rect for reduced motion.

## Interactive controls

Keep the buffers passed to `controls.attach` alive for the window. Call `controls.reset`
before each paint. The optional third argument selects `BALANCED`, `SOFT_FOCUS`, or
`HIGH_CONTRAST` for any theme. Inside a scrolling pane, set `canvas.scrollable` while
registering targets. Hit testing uses the clipped rectangle. Use `controls.bounds`
and `controls.reveal` to bring a keyboard target into view.

For a window, use `ui.attach_window(vertices, regions, window, view)`. Allocate
`draw.WORK_BYTES` for vertices and `ui.window_bytes()` for regions. This sets the physical
scale and attaches the accessibility tree if the host supports it. Publish the tree after
a successful present. [Levels](../../examples/apps/surface_levels/main.t4) is a complete
example of the same parameter controls as Studio. From the repository root:

```sh
mkdir -p .cache/levels
./tetra build -O2 --target linux-x64 --allocator=global -o .cache/levels/app \
  examples/apps/surface_levels/main.t4
.cache/levels/app
```

With `lib.ui.controls` imported as `ui`, draw a parameter once per frame:

```t4
let box = geom.rect(24.0, 76.0, 280.0, 36.0)
ui.parameter(canvas, window, box, 1, labels.gain(), levels.gain)
```

The rectangle places the track. Reserve 22 logical pixels above it for the title and
right-aligned value. Tracks 24–44 pixels high also use part of this space to reach a
44-pixel touch target. Keep IDs positive and stable. Keep the normalized value in the app:
use `ui.adjust_slider(value, key)` for arrows, Page Up/Down and Home/End. Use
`ui.fraction(ui.bounds(canvas, id), x)` on a pointer drag. For a range, pass the upper
value first, then `low` and `focus_low`. Pick the endpoint with `ui.lower_thumb(low, high, hit)`.

For custom units, pass `display: ui.label_text(label)` before reusing the formatter.
The control paints that text and reports it to assistive technology. By default it
formats percentages. Only use caption and label helpers for public display strings.
Use `ui.text_bytes` or an editor for private text so the host does not cache the run.

For a text field with composition and 16 undo steps, use `editor.session()` with a
separate `editor.SESSION_BYTES` buffer per field. Keep `editor.empty()` for a single line
without history. Use `editor.preedit` for uncommitted input. Apply committed text with
`editor.replace_bytes`. To reuse a Markdown preview, call `rich_text.render_inline` only
when the editor revision changes and pass the same buffers to `editor.paint_preview`.

## Liquid Glass

`lib.ui.compositor` runs the pure Tetra shaders in `liquid_glass.t4`. It uploads a
color texture and glyph atlas, renders the scene offscreen, captures it, and runs
two downsample and two upsample passes. The render graph reuses the half-size
target. The composite uses the original scene, the blur, and a premultiplied UI
layer. It applies refraction, color dispersion, and Fresnel rim light inside a
rounded signed-distance shape. A second shape can join it with a smooth minimum.

After opening the window, allocate `compositor.workspace_bytes(window)` once for
`compositor.present`. Graph-only hosts need only the push constants. On hosts with
batch images, the workspace includes two 256 × 144 RGBA8 planes. Without a graph, the
compositor computes the light field and refracted image there. The host scales only this
backdrop. If the host also lacks batch images, call `paint_fallback` before the controls.

On a host that advertises an adaptive batch, plain windows start without a render graph.
The first lit scene or lens requests a graph. After half a second of plain frames the
compositor releases the graph and goes back to 2D. A change of renderer also replaces the
font atlas. When `present` returns `host.RETRY`, repaint from application state before
presenting again. If the device is unavailable, the host can stay in 2D.

Start with `compositor.scene(bounds, color)` for a plain background. A plain scene only
needs `compositor.PUSH_BYTES` of workspace. For animated scenes, accumulate
`motion.frame_delta(elapsed, reduced)` in seconds. This pauses lighting without resetting
its phase and limits a long frame to 50 ms. Use elapsed wall time for deadlines.
Set `reuse_background: true` only after a successful frame with an unchanged scene,
viewport and workspace. This skips resampling the fallback image during a telemetry refresh.

The package includes the compiled shader bytes. To regenerate them, bootstrap
`./tetra` and run `bash packages/tetra-ui/shaders/rebuild.sh` with SPIRV-Tools.
The script joins the shader compiler's separate image and sampler descriptors
into the pairs that the Surface graph executor expects. Use `--check` to verify
the bundled bytes without changing them.
Keep the shader annotations when editing these files. The current `tetra fmt`
does not preserve them.

`liquid_glass.build` imports a scene texture with `BACKDROP` usage. It plans a capture,
Dual-Kawase downsample and upsample passes, and a composite. The composite keeps the original
capture and the filtered source live until it writes the present target. Follow `plan` in
engine pass order. `stage_at` gives resource IDs; `shader_for` maps each stage to a shader key.
Set any of the four keys with `shaders`, or replace its implementation in the host.

The separate GLSL reference `shaders/glass.frag` uses a full-screen triangle, normalized UVs,
and linear clamp-to-edge sampling. Specialization constant 0 selects capture, downsample,
upsample, or composite (values 0–3). For the composite, bind the stage source at 0 and
the capture at 1.
For stages that do not use the capture, bind a compatible dummy texture at 1 if required.
Binding 2 holds five `vec4` uniforms in this order:

| Uniform | Components |
| --- | --- |
| `first` | First rounded rectangle: x, y, width, height in pixels |
| `second` | Second rectangle in pixels; zero width or height disables it |
| `shapes` | First radius, second radius, smooth-min width in pixels, blur offset in texels |
| `optics` | Refraction and dispersion in pixels, Fresnel power, specular rim strength |
| `tint` | Linear RGB tint and tint mix, each from 0 to 1 |

## TDLib on Linux

`lib.tdlib.tdjson` binds the four functions in the
[official TDLib JSON C interface](https://core.telegram.org/tdlib/docs/td__json__client_8h.html).
Link a transport entry with `--target linux-x64 --allocator=arena --linker cc -l tdjson`.
Pass caller-owned `lib.core.wire` buffers. Process `receive` results in order, from one reader
thread. A result greater than zero is the byte count copied, without a trailing NUL.
If a response exceeds the output buffer, the call returns `TOO_SMALL` and discards that response.
Send `close` before exit and read until TDLib reports `authorizationStateClosed`.

Parse JSON in the allocation-backed lane with `lib.tdlib.json.parse`. Pass the document and its
decoded envelope to `models.chat`, `models.message`, `models.authorization`, or `models.error`.
Text fields refer to that document. Read them with `json.string` while it is alive.
The model preserves signed IDs and `models.extra` exposes `@extra` as raw JSON.
Request builders write UTF-8 JSON into a caller buffer and return its byte count.
The current compiler uses separate link lanes for the native transport and the global allocator.
An app can keep the transport in a helper process and pass JSON between the two.

## Run the checks

```sh
bash scripts/dev/bootstrap.sh
bash packages/tetra-ui/tests/check.sh
```

The runner builds the unit tests and the headless `examples/apps/tetragram_core_demo.t4` with
`--target linux-x64 --allocator=global`. It also builds and runs a separate C ABI fixture.
Neither test uses a Telegram account or needs a GPU. The runner accepts `test`, `demo`, or `ffi`
to select one check.
