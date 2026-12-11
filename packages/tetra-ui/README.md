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

## Liquid Glass

`lib.ui.compositor` runs the pure Tetra shaders in `liquid_glass.t4`. It uploads a
color texture and glyph atlas, renders the scene offscreen, captures it, and runs
two downsample and two upsample passes. The render graph reuses the half-size
target. The composite uses the original scene, the blur, and a premultiplied UI
layer. It applies refraction, color dispersion, and Fresnel rim light inside a
rounded signed-distance shape. A second shape can join it with a smooth minimum.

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
